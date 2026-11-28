package webui_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/webui"
)

func TestMissingUINamesRebuild(t *testing.T) {
	h := webui.NewHandler(webui.Config{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	for _, part := range []string{"no web UI", "make build-pwa"} {
		if !strings.Contains(body, part) {
			t.Fatalf("body %q missing %q", body, part)
		}
	}
}
