package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/skill"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/go-chi/chi/v5"
)

// APIDeps is the process boundary the project and session handlers mount on.
type APIDeps struct {
	Store           store.Store
	Engine          *session.SessionEngine
	WorkspaceRoots  []string
	Git             vcs.VCS
	Catalog         *LiveCatalog
	Agents          []config.AgentSpec
	Providers       []config.ProviderSpec
	Skills          []skill.Skill
	Rescan          RescanFunc
	ConnectProvider ConnectProviderFunc
	EventPublisher  func(store.Event)
}

type apiHandlers struct {
	deps  APIDeps
	cache *ReadCache
}

type capabilityAgent struct {
	ID       string          `json:"id"`
	Protocol config.Protocol `json:"protocol,omitempty"`
	Command  string          `json:"command,omitempty"`
	Models   []string        `json:"models"`
}

type capabilityProvider struct {
	ID      string   `json:"id"`
	BaseURL string   `json:"base_url,omitempty"`
	Models  []string `json:"models,omitempty"`
}

type projectJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	RootID    string `json:"root_id,omitempty"`
	VCSType   string `json:"vcs_type,omitempty"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
}

type createProjectRequest struct {
	Name      string `json:"name"`
	RootID    string `json:"root_id"`
	Path      string `json:"path"`
	InitGit   bool   `json:"init_git"`
	CreateDir bool   `json:"create_dir,omitempty"`
}

type patchProjectRequest struct {
	Path *string `json:"path"`
}

type diffStatJSON struct {
	Path      string `json:"path"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Binary    bool   `json:"binary,omitempty"`
}

type diffFileJSON struct {
	Path      string `json:"path"`
	Hunk      string `json:"hunk"`
	Truncated bool   `json:"truncated"`
}

type projectResponse struct {
	Project projectJSON `json:"project"`
}

type pageJSON[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor"`
}

// MountHandlers registers the /api/v1 project and session routes on r.
// r is the authenticated router already mounted at /api/v1.
func MountHandlers(r chi.Router, deps APIDeps) {
	if deps.EventPublisher == nil && deps.Engine != nil {
		deps.EventPublisher = deps.Engine.PublishPersisted
	}
	h := &apiHandlers{
		deps:  deps,
		cache: NewReadCache(deps.Git),
	}
	r.Get("/capabilities", h.getCapabilities)
	mountProviderHandlers(r, h)
	r.Get("/projects", h.listProjects)
	r.Post("/projects", h.createProject)
	r.Patch("/projects/{id}", h.patchProject)
	r.Get("/projects/{id}/diff", h.getProjectDiff)
	mountSessionHandlers(r, h)
}

func resolvedAgentModels(agent config.AgentSpec, providers []config.ProviderSpec) []string {
	models := agent.Models
	if len(models) == 0 {
		for _, provider := range providers {
			if provider.ID == agent.ID {
				models = provider.Models
				break
			}
		}
	}
	out := make([]string, len(models))
	copy(out, models)
	return out
}

func configuredModels(id string, agents []config.AgentSpec, providers []config.ProviderSpec) ([]string, bool) {
	for _, agent := range agents {
		if agent.ID == id {
			return resolvedAgentModels(agent, providers), true
		}
	}
	for _, provider := range providers {
		if provider.ID == id {
			out := make([]string, len(provider.Models))
			copy(out, provider.Models)
			return out, true
		}
	}
	return nil, false
}

func (h *apiHandlers) catalogSnapshot() CatalogSnapshot {
	if h.deps.Catalog != nil {
		return h.deps.Catalog.Snapshot()
	}
	return CatalogSnapshot{
		Agents:    h.deps.Agents,
		Providers: h.deps.Providers,
		Skills:    h.deps.Skills,
	}
}

type capabilitiesResponse struct {
	Agents         []capabilityAgent    `json:"agents"`
	Providers      []capabilityProvider `json:"providers"`
	Skills         []skill.Skill        `json:"skills"`
	WorkspaceRoots []string             `json:"workspace_roots"`
}

func (h *apiHandlers) capabilitiesResponse() capabilitiesResponse {
	snap := h.catalogSnapshot()
	agents := make([]capabilityAgent, 0, len(snap.Agents))
	for _, agent := range snap.Agents {
		agents = append(agents, capabilityAgent{
			ID:       agent.ID,
			Protocol: agent.Protocol,
			Command:  agent.Command,
			Models:   resolvedAgentModels(agent, snap.Providers),
		})
	}
	providers := make([]capabilityProvider, 0, len(snap.Providers))
	for _, provider := range snap.Providers {
		providers = append(providers, capabilityProvider{
			ID:      provider.ID,
			BaseURL: provider.BaseURL,
			Models:  append([]string(nil), provider.Models...),
		})
	}
	skills := snap.Skills
	if skills == nil {
		skills = []skill.Skill{}
	}
	workspaceRoots := make([]string, len(h.deps.WorkspaceRoots))
	copy(workspaceRoots, h.deps.WorkspaceRoots)
	return capabilitiesResponse{
		Agents:         agents,
		Providers:      providers,
		Skills:         skills,
		WorkspaceRoots: workspaceRoots,
	}
}

func (h *apiHandlers) getCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.capabilitiesResponse())
}

func (h *apiHandlers) listProjects(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: store is not configured"))
		return
	}
	limit, err := parseLimit(r.URL.Query().Get("limit"))
	if err != nil {
		writeBadRequest(w, r, err.Error())
		return
	}
	projects, next, err := h.deps.Store.ListProjects(r.Context(), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	items := make([]projectJSON, 0, len(projects))
	for _, project := range projects {
		items = append(items, projectToJSON(project, ""))
	}
	writeJSON(w, http.StatusOK, pageJSON[projectJSON]{
		Items:      items,
		NextCursor: next,
	})
}

func (h *apiHandlers) createProject(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: store is not configured"))
		return
	}
	var req createProjectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.RootID = strings.TrimSpace(req.RootID)
	if req.Name == "" {
		writeBadRequest(w, r, "name is required")
		return
	}
	if req.Path == "" {
		writeBadRequest(w, r, "path is required")
		return
	}
	canonical, err := config.ValidateWorkspacePath(h.deps.WorkspaceRoots, req.Path)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	info, statErr := os.Stat(canonical)
	switch {
	case errors.Is(statErr, os.ErrNotExist):
		if !req.CreateDir {
			WriteProblem(
				w,
				http.StatusNotFound,
				"DIRECTORY_NOT_FOUND",
				http.StatusText(http.StatusNotFound),
				fmt.Sprintf("Folder %q does not exist. Create it or choose an existing folder.", canonical),
				requestIDFromRequest(r),
			)
			return
		}
		if err := os.MkdirAll(canonical, 0o755); err != nil {
			writeAPIError(w, r, err)
			return
		}
	case statErr != nil:
		writeAPIError(w, r, statErr)
		return
	case !info.IsDir():
		writeBadRequest(w, r, fmt.Sprintf("path %q is not a directory", canonical))
		return
	}
	vcsType := ""
	if req.InitGit {
		if err := initGitRepository(r.Context(), canonical); err != nil {
			writeAPIError(w, r, err)
			return
		}
		vcsType = "git"
	} else if _, err := os.Stat(filepath.Join(canonical, ".git")); err == nil {
		vcsType = "git"
	}
	id, err := newResourceID("proj-")
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	project := store.Project{
		ID:      id,
		Name:    req.Name,
		Path:    canonical,
		VCSType: vcsType,
	}
	if err := h.deps.Store.CreateProject(r.Context(), project); err != nil {
		writeAPIError(w, r, err)
		return
	}
	stored, err := h.deps.Store.GetProject(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, projectResponse{Project: projectToJSON(stored, req.RootID)})
}

func (h *apiHandlers) patchProject(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: store is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	var req patchProjectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	if req.Path == nil {
		writeBadRequest(w, r, "path is required")
		return
	}
	if _, err := h.deps.Store.GetProject(r.Context(), id); err != nil {
		writeAPIError(w, r, err)
		return
	}
	canonical, err := config.ValidateWorkspacePath(h.deps.WorkspaceRoots, *req.Path)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	if err := h.deps.Store.UpdateProjectPath(r.Context(), id, canonical); err != nil {
		writeAPIError(w, r, err)
		return
	}
	if h.cache != nil {
		h.cache.Invalidate(id)
	}
	stored, err := h.deps.Store.GetProject(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, projectResponse{Project: projectToJSON(stored, "")})
}

func (h *apiHandlers) getProjectDiff(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: store is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	project, err := h.deps.Store.GetProject(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	query := r.URL.Query()
	if query.Get("stat") == "1" {
		if h.cache == nil {
			writeAPIError(w, r, errors.New("server: git driver is not configured"))
			return
		}
		stats, err := h.cache.DiffStat(r.Context(), project.ID, project.Path)
		if err != nil {
			writeCouldNotReadDiff(w, r)
			return
		}
		files := make([]diffStatJSON, 0, len(stats))
		for _, stat := range stats {
			files = append(files, diffStatJSON{
				Path:      stat.Path,
				Additions: stat.Additions,
				Deletions: stat.Deletions,
				Binary:    stat.Binary,
			})
		}
		writeJSON(w, http.StatusOK, struct {
			Files []diffStatJSON `json:"files"`
		}{Files: files})
		return
	}
	file := query.Get("file")
	if file == "" {
		writeBadRequest(w, r, "stat=1 or file is required")
		return
	}
	if h.deps.Git == nil {
		writeAPIError(w, r, errors.New("server: git driver is not configured"))
		return
	}
	diff, err := h.deps.Git.DiffFile(r.Context(), project.Path, file, 0)
	if err != nil {
		writeCouldNotReadDiff(w, r)
		return
	}
	writeJSON(w, http.StatusOK, diffFileJSON{
		Path:      diff.Path,
		Hunk:      diff.Hunk,
		Truncated: diff.Truncated,
	})
}

const couldNotReadDiffDetail = "Could not read the project diff."

func writeCouldNotReadDiff(w http.ResponseWriter, r *http.Request) {
	WriteProblem(
		w,
		http.StatusInternalServerError,
		"INTERNAL_ERROR",
		http.StatusText(http.StatusInternalServerError),
		couldNotReadDiffDetail,
		requestIDFromRequest(r),
	)
}

func projectToJSON(project store.Project, rootID string) projectJSON {
	return projectJSON{
		ID:        project.ID,
		Name:      project.Name,
		Path:      project.Path,
		RootID:    rootID,
		VCSType:   project.VCSType,
		UpdatedAt: project.UpdatedAt,
	}
}

func initGitRepository(ctx context.Context, dir string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, "git", "init", "-b", "main")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git init %q: %w (%s)", dir, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func newResourceID(prefix string) (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("server: generate id: %w", err)
	}
	return prefix + hex.EncodeToString(buf[:]), nil
}

func parseLimit(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, errors.New("limit must be a non-negative integer")
	}
	return n, nil
}

func decodeJSON(r *http.Request, dest any) error {
	if r.Body == nil {
		return errors.New("request body is required")
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dest); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeBadRequest(w http.ResponseWriter, r *http.Request, detail string) {
	WriteProblem(
		w,
		http.StatusBadRequest,
		"BAD_REQUEST",
		http.StatusText(http.StatusBadRequest),
		detail,
		requestIDFromRequest(r),
	)
}

func writeAPIError(w http.ResponseWriter, r *http.Request, err error) {
	status, code := classifyAPIError(err)
	detail := strings.TrimSpace(err.Error())
	if detail == "" {
		detail = http.StatusText(status)
	}
	WriteProblem(w, status, code, http.StatusText(status), detail, requestIDFromRequest(r))
}

func classifyAPIError(err error) (int, string) {
	var maxBytes *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytes):
		return http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE"
	case errors.Is(err, config.ErrWorkspacePathRejected):
		return http.StatusForbidden, "FORBIDDEN"
	case errors.Is(err, store.ErrNotFound), errors.Is(err, session.ErrSessionNotFound):
		return http.StatusNotFound, "NOT_FOUND"
	case errors.Is(err, store.ErrInvalidCursor):
		return http.StatusBadRequest, "BAD_REQUEST"
	case errors.Is(err, session.ErrInvalidTransition), errors.Is(err, session.ErrWorkingTreeBusy), errors.Is(err, session.ErrSessionFolderMissing), errors.Is(err, session.ErrPermissionExpired):
		return http.StatusConflict, "CONFLICT"
	case errors.Is(err, session.ErrProviderNotFound):
		return http.StatusBadRequest, "BAD_REQUEST"
	case err != nil && strings.Contains(err.Error(), "UNIQUE constraint"):
		return http.StatusConflict, "CONFLICT"
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR"
	}
}
