package webui

import (
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

const assetCacheControl = "public, max-age=31536000, immutable"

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
}

// NewHandler serves the PWA described by cfg.
func NewHandler(cfg Config) http.Handler {
	return &handler{files: cfg.FS}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.files == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	rel, ok := relativePath(r.URL.Path)
	if !ok || !isAssetPath(rel) {
		http.Error(w, http.StatusText(http.StatusNotImplemented), http.StatusNotImplemented)
		return
	}
	h.serveAsset(w, r, rel)
}

func (h *handler) serveAsset(w http.ResponseWriter, r *http.Request, rel string) {
	encoding := chooseEncoding(r.Header.Get("Accept-Encoding"), h.files, rel)
	name := rel
	if encoding != "" {
		name = rel + "." + encodingSuffix(encoding)
	}
	data, err := readRegular(h.files, name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	hdr := w.Header()
	hdr.Set("Cache-Control", assetCacheControl)
	hdr.Set("Content-Type", contentType(rel))
	hdr.Set("Vary", "Accept-Encoding")
	if encoding != "" {
		hdr.Set("Content-Encoding", encoding)
	}
	hdr.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func isAssetPath(rel string) bool {
	return rel == "assets" || strings.HasPrefix(rel, "assets/")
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
