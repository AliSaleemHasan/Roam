package webui

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/server"
)

const (
	assetCacheControl = "public, max-age=31536000, immutable"
	indexCacheControl = "no-cache"
)

// Config selects the PWA filesystem and the optional Vite dev proxy.
type Config struct {
	// FS is the PWA tree (index.html, assets, and precompressed siblings).
	FS fs.FS
	// DevProxy is the Vite origin, such as http://127.0.0.1:5173.
	// Empty serves FS. When set, non-API routes are reverse-proxied and /api is not.
	DevProxy string
}

type handler struct {
	files fs.FS
	proxy *httputil.ReverseProxy
}

// NewHandler serves the PWA described by cfg.
func NewHandler(cfg Config) http.Handler {
	h := &handler{files: cfg.FS}
	origin := strings.TrimSpace(cfg.DevProxy)
	if origin == "" {
		return h
	}
	target, err := url.Parse(origin)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isAPI(r.URL.Path) {
				writeNotFound(w, r)
				return
			}
			http.Error(w, "invalid dev proxy", http.StatusBadGateway)
		})
	}
	h.proxy = httputil.NewSingleHostReverseProxy(target)
	h.proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
	}
	return h
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if isAPI(r.URL.Path) {
		writeNotFound(w, r)
		return
	}
	if h.proxy != nil {
		h.proxy.ServeHTTP(w, r)
		return
	}
	if h.files == nil {
		http.Error(w, "This Roam binary has no web UI. From the repo, run: make build-pwa\nThen start roam up again and open this same URL.\n", http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	rel, ok := relativePath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, encoding, err := h.openRepresentation(rel, r.Header.Get("Accept-Encoding"))
	if err == nil {
		writeStatic(w, r, rel, data, encoding)
		return
	}
	if !errors.Is(err, fs.ErrNotExist) {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if isAssetPath(rel) || looksLikeFile(rel) {
		http.NotFound(w, r)
		return
	}
	h.serveIndex(w, r)
}

func (h *handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	data, encoding, err := h.openRepresentation("index.html", r.Header.Get("Accept-Encoding"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	writeStatic(w, r, "index.html", data, encoding)
}

func (h *handler) openRepresentation(rel, accept string) ([]byte, string, error) {
	encoding := chooseEncoding(accept, h.files, rel)
	name := rel
	if encoding != "" {
		name = rel + "." + encodingSuffix(encoding)
	}
	data, err := readRegular(h.files, name)
	return data, encoding, err
}

func writeStatic(w http.ResponseWriter, r *http.Request, name string, data []byte, encoding string) {
	etag := etagFor(data)
	hdr := w.Header()
	hdr.Set("ETag", etag)
	hdr.Set("Content-Type", contentType(name))
	if encoding != "" {
		hdr.Set("Content-Encoding", encoding)
	}
	if isAssetPath(name) {
		hdr.Set("Cache-Control", assetCacheControl)
		hdr.Set("Vary", "Accept-Encoding")
	} else if name == "index.html" {
		hdr.Set("Cache-Control", indexCacheControl)
	}
	if ifNoneMatch(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hdr.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func writeNotFound(w http.ResponseWriter, r *http.Request) {
	server.WriteProblem(
		w,
		http.StatusNotFound,
		"NOT_FOUND",
		http.StatusText(http.StatusNotFound),
		"the requested resource was not found",
		requestID(r),
	)
}

func isAPI(urlPath string) bool {
	cleaned := path.Clean("/" + strings.TrimPrefix(urlPath, "/"))
	return cleaned == "/api" || strings.HasPrefix(cleaned, "/api/")
}

func isAssetPath(rel string) bool {
	return rel == "assets" || strings.HasPrefix(rel, "assets/")
}

func looksLikeFile(rel string) bool {
	return strings.Contains(path.Base(rel), ".")
}

func relativePath(urlPath string) (string, bool) {
	if urlPath == "" {
		urlPath = "/"
	}
	cleaned := path.Clean("/" + strings.TrimPrefix(urlPath, "/"))
	if cleaned == "/" {
		return "index.html", true
	}
	rel := strings.TrimPrefix(cleaned, "/")
	if !fs.ValidPath(rel) {
		return "", false
	}
	return rel, true
}

func readRegular(files fs.FS, name string) ([]byte, error) {
	if files == nil || !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	info, err := fs.Stat(files, name)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fs.ErrNotExist
	}
	return fs.ReadFile(files, name)
}

func contentType(name string) string {
	ctype := mime.TypeByExtension(path.Ext(name))
	if ctype == "" {
		return "application/octet-stream"
	}
	return ctype
}

func etagFor(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func ifNoneMatch(header, etag string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	want := trimWeak(etag)
	for _, part := range strings.Split(header, ",") {
		if trimWeak(part) == want {
			return true
		}
	}
	return false
}

func trimWeak(tag string) string {
	tag = strings.TrimSpace(tag)
	if len(tag) >= 2 && (tag[0] == 'W' || tag[0] == 'w') && tag[1] == '/' {
		tag = strings.TrimSpace(tag[2:])
	}
	return tag
}

func requestID(r *http.Request) string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.Header.Get("X-Request-Id"))
}

func encodingSuffix(encoding string) string {
	if encoding == "gzip" {
		return "gz"
	}
	return encoding
}

type acceptCoding struct {
	name string
	q    float64
}

func chooseEncoding(header string, files fs.FS, rel string) string {
	if strings.TrimSpace(header) == "" {
		return ""
	}
	codings := parseAcceptEncoding(header)
	type candidate struct {
		encoding string
		q        float64
		name     string
	}
	candidates := []candidate{
		{encoding: "br", q: codingQ(codings, "br"), name: rel + ".br"},
		{encoding: "gzip", q: codingQ(codings, "gzip"), name: rel + ".gz"},
	}
	best := ""
	bestQ := 0.0
	for _, c := range candidates {
		if c.q <= 0 || !fileExists(files, c.name) {
			continue
		}
		if best == "" || c.q > bestQ {
			best = c.encoding
			bestQ = c.q
		}
	}
	return best
}

func fileExists(files fs.FS, name string) bool {
	if files == nil || !fs.ValidPath(name) {
		return false
	}
	info, err := fs.Stat(files, name)
	return err == nil && !info.IsDir()
}

func parseAcceptEncoding(header string) []acceptCoding {
	parts := strings.Split(header, ",")
	out := make([]acceptCoding, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name := part
		q := 1.0
		if semi := strings.Index(part, ";"); semi >= 0 {
			name = strings.TrimSpace(part[:semi])
			for _, param := range strings.Split(part[semi+1:], ";") {
				key, val, ok := strings.Cut(strings.TrimSpace(param), "=")
				if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") {
					continue
				}
				parsed, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
				if err != nil {
					continue
				}
				q = parsed
			}
		}
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		out = append(out, acceptCoding{name: name, q: q})
	}
	return out
}

func codingQ(codings []acceptCoding, name string) float64 {
	explicit := false
	q := 0.0
	star := false
	starQ := 0.0
	for _, c := range codings {
		if c.name == name {
			explicit = true
			q = c.q
		}
		if c.name == "*" {
			star = true
			starQ = c.q
		}
	}
	if explicit {
		return q
	}
	if star {
		return starQ
	}
	return 0
}
