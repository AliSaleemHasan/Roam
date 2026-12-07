package server_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
)

const projectKeepFile = "keep.txt"

func TestDeletePausedSessionKeepsProject(t *testing.T) {
	const (
		projectID = "proj-delete-paused"
		sessionID = "sess-delete-paused"
		name      = "Paused project"
		marker    = "paused-project\n"
	)
	h := newHandlerHarness(t, &fakeGit{})
	projectPath := mkdirUnder(t, h.root, "delete-paused")
	writeProjectMarker(t, projectPath, marker)
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        projectID,
		Name:      name,
		Path:      projectPath,
		UpdatedAt: 21,
	})
	mustSeedSession(t, h.fx.store, store.Session{
		ID:        sessionID,
		ProjectID: projectID,
		AgentID:   "agt",
		ModelID:   "m1",
		Status:    string(agent.StatePausedResumable),
		UpdatedAt: 21,
	})

	before := getStoredSession(t, h, sessionID)
	if before.status != string(agent.StatePausedResumable) {
		t.Fatalf("setup session status = %q, want paused_resumable", before.status)
	}

	rec := deleteSessionRequest(h, sessionID)
	assertNoContent(t, rec)
	assertSessionRowGone(t, h, sessionID)
	assertProjectKept(t, h, projectID, name, projectPath, marker)
}

func TestDeleteUnknownSessionReturnsNoContent(t *testing.T) {
	h := newHandlerHarness(t, &fakeGit{})
	rec := deleteSessionRequest(h, "sess-never-created")
	assertNoContent(t, rec)
}

func TestDeleteRunningSessionWhenProviderCannotPause(t *testing.T) {
	const (
		projectID = "proj-delete-refuse"
		sessionID = "sess-delete-refuse"
	)
	h := newStopHarness(t, newPauseRefusingProvider())
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        projectID,
		Name:      "Delete refuse",
		Path:      mkdirUnder(t, h.root, "delete-refuse"),
		UpdatedAt: 22,
	})
	startSession(t, h.eng, projectID, sessionID, "agt", "m1", "stay running")

	before, err := h.fx.store.GetSession(context.Background(), sessionID)
	if err != nil || before.Status != string(agent.StateRunning) || before.ID != sessionID {
		t.Fatalf("setup session = %+v err=%v, want running %s", before, err, sessionID)
	}

	rec := deleteSessionRequest(h, sessionID)
	failures := stopProblemMismatches(rec)
	after, err := h.fx.store.GetSession(context.Background(), sessionID)
	if err != nil {
		failures = append(failures, fmt.Sprintf("GetSession after DELETE err = %v, want the running row to remain", err))
	} else if after.ID != sessionID || after.Status != string(agent.StateRunning) || after.ProjectID != projectID {
		failures = append(failures, fmt.Sprintf("session after DELETE = id %q status %q project %q, want %s running %s", after.ID, after.Status, after.ProjectID, sessionID, projectID))
	}
	if len(failures) > 0 {
		t.Fatalf("DELETE of a running session whose provider cannot pause:\n%s", strings.Join(failures, "\n"))
	}
}

func TestDeleteRemovesWorktreeButNotProjectDirectory(t *testing.T) {
	const (
		gitProjectID   = "proj-delete-wt"
		gitSessionID   = "sess-delete-wt"
		gitName        = "Worktree repo"
		gitMarker      = "git-project\n"
		plainProjectID = "proj-delete-plain"
		plainSessionID = "sess-delete-plain"
		plainName      = "Plain project"
		plainMarker    = "plain-project\n"
	)
	h := newHandlerHarness(t, &fakeGit{})
	gitPath := mkdirUnder(t, h.root, "delete-worktree-repo")
	initGitRepoAt(t, gitPath)
	writeProjectMarker(t, gitPath, gitMarker)
	plainPath := mkdirUnder(t, h.root, "delete-plain-project")
	writeProjectMarker(t, plainPath, plainMarker)

	mustSeedProject(t, h.fx.store, store.Project{
		ID:        gitProjectID,
		Name:      gitName,
		Path:      gitPath,
		VCSType:   "git",
		UpdatedAt: 23,
	})
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        plainProjectID,
		Name:      plainName,
		Path:      plainPath,
		UpdatedAt: 24,
	})

	useWorktree := true
	created, err := h.eng.Create(context.Background(), session.CreateRequest{
		SessionID:     gitSessionID,
		ProjectID:     gitProjectID,
		AgentID:       "agt",
		ModelID:       "m1",
		InitialPrompt: "with worktree",
		UseWorktree:   &useWorktree,
	})
	if err != nil {
		t.Fatalf("create worktree session: %v", err)
	}
	worktree := created.WorktreePath
	if worktree == "" || worktree == gitPath || strings.HasPrefix(worktree, gitPath+string(os.PathSeparator)) {
		t.Fatalf("worktree path = %q, want a roam worktree outside %s", worktree, gitPath)
	}
	if info, err := os.Stat(worktree); err != nil || !info.IsDir() {
		t.Fatalf("worktree %s before delete: err=%v", worktree, err)
	}

	startSession(t, h.eng, plainProjectID, plainSessionID, "agt", "m1", "no worktree")
	plainSess, err := h.fx.store.GetSession(context.Background(), plainSessionID)
	if err != nil {
		t.Fatalf("GetSession(%s): %v", plainSessionID, err)
	}
	if plainSess.WorktreePath != "" {
		t.Fatalf("session without a worktree has worktree_path %q", plainSess.WorktreePath)
	}

	pauseLiveSession(t, h.eng, h.provider, gitSessionID)
	pauseLiveSession(t, h.eng, h.provider, plainSessionID)
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("worktree %s was removed before DELETE: %v", worktree, err)
	}

	var failures []string
	failures = append(failures, noContentMismatches(deleteSessionRequest(h, gitSessionID), "worktree session")...)
	if _, err := os.Lstat(worktree); !errors.Is(err, os.ErrNotExist) {
		failures = append(failures, fmt.Sprintf("worktree %s after DELETE err=%v, want it removed", worktree, err))
	}
	failures = append(failures, projectKeptMismatches(h, gitProjectID, gitName, gitPath, gitMarker)...)

	failures = append(failures, noContentMismatches(deleteSessionRequest(h, plainSessionID), "session without a worktree")...)
	failures = append(failures, projectKeptMismatches(h, plainProjectID, plainName, plainPath, plainMarker)...)
	if len(failures) > 0 {
		t.Fatalf("delete worktree vs project directory:\n%s", strings.Join(failures, "\n"))
	}
}

func deleteSessionRequest(h *handlerHarness, id string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.request(http.MethodDelete, "/api/v1/sessions/"+id, nil, "")
}

func assertNoContent(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if mismatches := noContentMismatches(rec, "session"); len(mismatches) > 0 {
		t.Fatal(mismatches[0])
	}
}

func noContentMismatches(rec *httptest.ResponseRecorder, label string) []string {
	if rec.Code == http.StatusNoContent && rec.Body.Len() == 0 {
		return nil
	}
	return []string{fmt.Sprintf("DELETE %s status = %d, body = %q, want 204 and an empty body", label, rec.Code, rec.Body.String())}
}

func assertSessionRowGone(t *testing.T, h *handlerHarness, id string) {
	t.Helper()
	_, err := h.fx.store.GetSession(context.Background(), id)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetSession(%s) err = %v, want ErrNotFound", id, err)
	}
	rec := h.request(http.MethodGet, "/api/v1/sessions/"+id, nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/v1/sessions/%s after DELETE status = %d, want 404 (body: %s)", id, rec.Code, rec.Body.String())
	}
}

func assertProjectKept(t *testing.T, h *handlerHarness, id, name, path, marker string) {
	t.Helper()
	if failures := projectKeptMismatches(h, id, name, path, marker); len(failures) > 0 {
		t.Fatalf("project was not kept:\n%s", strings.Join(failures, "\n"))
	}
}

func projectKeptMismatches(h *handlerHarness, id, name, path, markerBody string) []string {
	var failures []string
	got, err := h.fx.store.GetProject(context.Background(), id)
	if err != nil {
		return []string{fmt.Sprintf("GetProject(%s) err = %v, want the project row to remain", id, err)}
	}
	if got.ID != id || got.Name != name || got.Path != path {
		failures = append(failures, fmt.Sprintf("project %s = id %q name %q path %q, want id %q name %q path %q", id, got.ID, got.Name, got.Path, id, name, path))
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		mode := os.FileMode(0)
		if info != nil {
			mode = info.Mode()
		}
		failures = append(failures, fmt.Sprintf("project directory %s err=%v mode=%v, want the original directory", path, statErr, mode))
	}
	body, readErr := os.ReadFile(filepath.Join(path, projectKeepFile))
	if readErr != nil || string(body) != markerBody {
		failures = append(failures, fmt.Sprintf("project marker at %s err=%v body=%q, want %q", path, readErr, body, markerBody))
	}
	return failures
}

func writeProjectMarker(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, projectKeepFile), []byte(body), 0o644); err != nil {
		t.Fatalf("write project marker: %v", err)
	}
}
