package webui_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/webui"
)

// fixture is an in-memory PWA tree. Precompressed siblings are sentinel bytes,
// not a recompression of assets/app.js, so the handler must serve the FS it was given.
func fixture() fstest.MapFS {
	return fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html><title>roam</title>")},
		"assets/app.js":    {Data: []byte("raw-asset-bytes")},
		"assets/app.js.br": {Data: []byte("brotli-asset-bytes")},
		"assets/app.js.gz": {Data: []byte("gzip-asset-bytes")},
	}
}

func readFixture(t *testing.T, files fs.FS, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(files, name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func get(h http.Handler, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func assertProblemNotFound(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d; body = %q", rec.Code, http.StatusNotFound, rec.Body.Bytes())
	}
	if got := rec.Header().Get("Content-Type"); got != server.ProblemContentType {
		t.Errorf("Content-Type = %q, want %q", got, server.ProblemContentType)
	}
	var got server.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Errorf("decode problem: %v; body = %q", err, rec.Body.Bytes())
		return
	}
	wantRec := httptest.NewRecorder()
	server.WriteProblem(
		wantRec,
		http.StatusNotFound,
		"NOT_FOUND",
		http.StatusText(http.StatusNotFound),
		got.Detail,
		got.RequestID,
	)
	var want server.Problem
	if err := json.Unmarshal(wantRec.Body.Bytes(), &want); err != nil {
		t.Fatalf("encode expected problem: %v", err)
	}
	if got != want {
		t.Errorf("problem = %+v, want %+v", got, want)
	}
}

func TestAssetBrotliEncodingAndImmutableCache(t *testing.T) {
	files := fixture()
	h := webui.NewHandler(webui.Config{FS: files})
	rec := get(h, "/assets/app.js", map[string]string{"Accept-Encoding": "br"})

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d; body = %q", rec.Code, http.StatusOK, rec.Body.Bytes())
	}
	if got := rec.Header().Get("Content-Encoding"); got != "br" {
		t.Errorf("Content-Encoding = %q, want %q", got, "br")
	}
	const wantCache = "public, max-age=31536000, immutable"
	if got := rec.Header().Get("Cache-Control"); got != wantCache {
		t.Errorf("Cache-Control = %q, want %q", got, wantCache)
	}
	want := readFixture(t, files, "assets/app.js.br")
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Errorf("body = %q, want precompressed brotli bytes %q", rec.Body.Bytes(), want)
	}
}

func TestAssetGzipAndRawEncoding(t *testing.T) {
	files := fixture()
	h := webui.NewHandler(webui.Config{FS: files})

	gzipRec := get(h, "/assets/app.js", map[string]string{"Accept-Encoding": "gzip"})
	if gzipRec.Code != http.StatusOK {
		t.Errorf("gzip status = %d, want %d; body = %q", gzipRec.Code, http.StatusOK, gzipRec.Body.Bytes())
	}
	if got := gzipRec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Errorf("Content-Encoding = %q, want %q", got, "gzip")
	}
	wantGzip := readFixture(t, files, "assets/app.js.gz")
	if !bytes.Equal(gzipRec.Body.Bytes(), wantGzip) {
		t.Errorf("gzip body = %q, want precompressed gzip bytes %q", gzipRec.Body.Bytes(), wantGzip)
	}

	rawRec := get(h, "/assets/app.js", nil)
	if rawRec.Code != http.StatusOK {
		t.Errorf("raw status = %d, want %d; body = %q", rawRec.Code, http.StatusOK, rawRec.Body.Bytes())
	}
	if got := rawRec.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("Content-Encoding = %q, want empty for raw bytes", got)
	}
	wantRaw := readFixture(t, files, "assets/app.js")
	if !bytes.Equal(rawRec.Body.Bytes(), wantRaw) {
		t.Errorf("raw body = %q, want %q", rawRec.Body.Bytes(), wantRaw)
	}
}

func TestSPAFallbackETagAndAPIProblem(t *testing.T) {
	files := fixture()
	h := webui.NewHandler(webui.Config{FS: files})
	index := readFixture(t, files, "index.html")

	pair := get(h, "/pair", nil)
	if pair.Code != http.StatusOK {
		t.Errorf("GET /pair status = %d, want %d; body = %q", pair.Code, http.StatusOK, pair.Body.Bytes())
	}
	if !bytes.Equal(pair.Body.Bytes(), index) {
		t.Errorf("GET /pair body = %q, want index.html %q", pair.Body.Bytes(), index)
	}
	etag := pair.Header().Get("ETag")
	if etag == "" {
		t.Errorf("GET /pair ETag is empty")
	}

	session := get(h, "/sessions/abc", nil)
	if session.Code != http.StatusOK {
		t.Errorf("GET /sessions/abc status = %d, want %d; body = %q", session.Code, http.StatusOK, session.Body.Bytes())
	}
	if !bytes.Equal(session.Body.Bytes(), index) {
		t.Errorf("GET /sessions/abc body = %q, want index.html %q", session.Body.Bytes(), index)
	}

	if etag != "" {
		cond := get(h, "/pair", map[string]string{"If-None-Match": etag})
		if cond.Code != http.StatusNotModified {
			t.Errorf("conditional GET /pair status = %d, want %d; body = %q", cond.Code, http.StatusNotModified, cond.Body.Bytes())
		}
		if cond.Body.Len() != 0 {
			t.Errorf("conditional GET /pair body = %q, want empty", cond.Body.Bytes())
		}
	}

	assertProblemNotFound(t, get(h, "/api/does-not-exist", nil))
}

func TestDevProxyForwardsNonAPIOnly(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	vite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.Path)
		mu.Unlock()
		w.Header().Set("X-Vite", "1")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("vite:" + r.URL.Path))
	}))
	t.Cleanup(vite.Close)

	h := webui.NewHandler(webui.Config{FS: fixture(), DevProxy: vite.URL})
	rec := get(h, "/pair", nil)
	if rec.Code != http.StatusOK {
		t.Errorf("GET /pair status = %d, want %d; body = %q", rec.Code, http.StatusOK, rec.Body.Bytes())
	}
	if got := rec.Header().Get("X-Vite"); got != "1" {
		t.Errorf("GET /pair X-Vite = %q, want %q (route was not forwarded)", got, "1")
	}
	if got, want := rec.Body.String(), "vite:/pair"; got != want {
		t.Errorf("GET /pair body = %q, want %q", got, want)
	}

	api := get(h, "/api/does-not-exist", nil)
	if got := api.Header().Get("X-Vite"); got != "" {
		t.Errorf("GET /api/does-not-exist X-Vite = %q, want empty", got)
	}
	if bytes.HasPrefix(api.Body.Bytes(), []byte("vite:")) {
		t.Errorf("GET /api/does-not-exist body = %q, want it not to come from Vite", api.Body.Bytes())
	}

	mu.Lock()
	paths := append([]string(nil), seen...)
	mu.Unlock()
	forwardedPair := false
	for _, path := range paths {
		if path == "/pair" {
			forwardedPair = true
		}
		if path == "/api/does-not-exist" {
			t.Errorf("Vite received API path %s", path)
		}
	}
	if !forwardedPair {
		t.Errorf("Vite did not receive /pair; seen = %v", paths)
	}
}
