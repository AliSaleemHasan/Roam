package server

import (
	"net/http"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/skill"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/go-chi/chi/v5"
)

// APIDeps is the process boundary the project and session handlers mount on.
type APIDeps struct {
	Store          store.Store
	Engine         *session.SessionEngine
	WorkspaceRoots []string
	Git            vcs.VCS
	Agents         []config.AgentSpec
	Providers      []config.ProviderSpec
	Skills         []skill.Skill
	Forges         []discovery.ForgeStatus
}

// MountHandlers registers the /api/v1 project and session routes on r.
// r is the authenticated router already mounted at /api/v1.
func MountHandlers(r chi.Router, deps APIDeps) {
	cache := NewReadCache(deps.Git)

	r.Get("/capabilities", notImplemented)
	r.Get("/projects", notImplemented)
	r.Post("/projects", notImplemented)
	r.Patch("/projects/{id}", notImplemented)
	r.Get("/projects/{id}/diff", handleProjectDiff(cache))
	mountSessionHandlers(r)
}

func notImplemented(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w, r)
}

func writeNotImplemented(w http.ResponseWriter, r *http.Request) {
	WriteProblem(
		w,
		http.StatusNotImplemented,
		"NOT_IMPLEMENTED",
		http.StatusText(http.StatusNotImplemented),
		"handler not implemented",
		requestIDFromRequest(r),
	)
}

func handleProjectDiff(cache *ReadCache) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cache != nil && r.URL.Query().Get("stat") == "1" {
			_, _ = cache.DiffStat(r.Context(), chi.URLParam(r, "id"), "")
		}
		writeNotImplemented(w, r)
	}
}
