package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/discovery"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/skill"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/go-chi/chi/v5"
)

const (
	diffStatPath      = "docs/plan.md"
	diffStatAdditions = 7
	diffStatDeletions = 2
	diffHunkMarker    = "HUNK_MARKER_027"
)

func TestHandlersMatchPlanContracts(t *testing.T) {
	git := &fakeGit{
		stat: []vcs.FileDiffStat{{
			Path:      diffStatPath,
			Additions: diffStatAdditions,
			Deletions: diffStatDeletions,
		}},
		file: vcs.FileDiff{
			Path:      diffStatPath,
			Hunk:      "@@ -1 +1 @@\n-" + diffHunkMarker + "\n+new\n",
			Truncated: true,
		},
	}
	h := newHandlerHarness(t, git)
	seedHandlerContracts(t, h)

	cases := []struct {
		name string
		run  func(*handlerHarness) error
	}{
		{name: "GET /api/v1/capabilities", run: checkCapabilities},
		{name: "GET /api/v1/projects", run: checkProjectList},
		{name: "POST /api/v1/projects", run: checkCreateProject},
		{name: "PATCH /api/v1/projects/:id", run: checkPatchProject},
		{name: "GET /api/v1/projects/:id/diff?stat=1", run: checkDiffStat},
		{name: "GET /api/v1/projects/:id/diff?file=", run: checkDiffFile},
		{name: "GET /api/v1/sessions", run: checkSessionList},
		{name: "POST /api/v1/sessions", run: checkCreateSession},
		{name: "GET /api/v1/sessions/:id", run: checkGetSession},
		{name: "POST /api/v1/sessions/:id/input", run: checkSessionInput},
		{name: "POST /api/v1/sessions/:id/input multipart", run: checkSessionAudioInput},
		{name: "POST /api/v1/sessions/:id/resume", run: checkResume},
		{name: "POST /api/v1/sessions/:id/handoff", run: checkHandoff},
		{name: "POST /api/v1/sessions/:id/permission/:perm_id", run: checkPermissionReply},
		{name: "POST /api/v1/sessions/:id/stop", run: checkStop},
	}

	var failed []string
	for _, tc := range cases {
		if err := tc.run(h); err != nil {
			failed = append(failed, tc.name+": "+err.Error())
		}
	}
	if len(failed) > 0 {
		t.Fatalf("API contract mismatches (%d):\n%s", len(failed), strings.Join(failed, "\n"))
	}
}

func TestDiffStatCoalescesAndInvalidates(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseAll := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseAll()

	git := &fakeGit{
		stat: []vcs.FileDiffStat{{
			Path:      diffStatPath,
			Additions: diffStatAdditions,
			Deletions: diffStatDeletions,
		}},
		onDiffStat: func() {
			select {
			case entered <- struct{}{}:
			default:
			}
			<-release
		},
	}
	h := newHandlerHarness(t, git)
	projectPath := mkdirUnder(t, h.root, "coalesce-before")
	nextPath := mkdirUnder(t, h.root, "coalesce-after")
	canonicalNext, err := config.ValidateWorkspacePath([]string{h.root}, nextPath)
	if err != nil {
		t.Fatalf("canonicalize patch path: %v", err)
	}
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        "proj-coalesce",
		Name:      "Coalesce",
		Path:      projectPath,
		VCSType:   "git",
		UpdatedAt: 10,
	})

	const diffURL = "/api/v1/projects/proj-coalesce/diff?stat=1"
	var recs [2]*httptest.ResponseRecorder
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			recs[i] = h.request(http.MethodGet, diffURL, nil, "")
		}(i)
	}

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
	}
	select {
	case <-entered:
	case <-time.After(200 * time.Millisecond):
	}
	releaseAll()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for concurrent diff?stat=1 requests")
	}

	concurrentCalls := git.calls()
	var failed []string
	for i, rec := range recs {
		if rec == nil || rec.Code != http.StatusOK || !diffStatBody(rec.Body.String()) {
			body := ""
			code := 0
			if rec != nil {
				code = rec.Code
				body = rec.Body.String()
			}
			failed = append(failed, fmt.Sprintf("concurrent diff response %d: status %d body %s", i, code, body))
		}
	}
	if concurrentCalls != 1 {
		failed = append(failed, fmt.Sprintf("concurrent diff?stat=1 git invocations = %d, want 1", concurrentCalls))
	}

	callsBeforeHit := git.calls()
	cached := h.request(http.MethodGet, diffURL, nil, "")
	if cached.Code != http.StatusOK || !diffStatBody(cached.Body.String()) {
		failed = append(failed, fmt.Sprintf("cached diff response: status %d body %s", cached.Code, cached.Body.String()))
	}
	if got := git.calls(); got != callsBeforeHit || got != 1 {
		failed = append(failed, fmt.Sprintf("cache-hit read called git again: git invocations %d before cached read and %d after, want 1", callsBeforeHit, got))
	}

	patchBody, err := json.Marshal(map[string]string{"path": canonicalNext})
	if err != nil {
		t.Fatalf("encode patch: %v", err)
	}
	patchRec := h.jsonRequest(http.MethodPatch, "/api/v1/projects/proj-coalesce", string(patchBody))
	if patchRec.Code != http.StatusOK {
		failed = append(failed, fmt.Sprintf("PATCH project path status = %d, want 200 (body: %s)", patchRec.Code, patchRec.Body.String()))
	} else {
		stored, err := h.fx.store.GetProject(context.Background(), "proj-coalesce")
		if err != nil {
			failed = append(failed, fmt.Sprintf("project after patch: %v", err))
		} else if stored.Path != canonicalNext {
			failed = append(failed, fmt.Sprintf("project path after patch = %q, want %q", stored.Path, canonicalNext))
		}
	}

	callsAfterWrite := git.calls()
	follow := h.request(http.MethodGet, diffURL, nil, "")
	if follow.Code != http.StatusOK || !diffStatBody(follow.Body.String()) {
		failed = append(failed, fmt.Sprintf("diff after write: status %d body %s", follow.Code, follow.Body.String()))
	}
	if got := git.calls(); got != callsAfterWrite+1 || got != 2 {
		failed = append(failed, fmt.Sprintf("write did not invalidate diff cache: git invocations %d before follow-up read and %d after, want 2", callsAfterWrite, got))
	}

	if len(failed) > 0 {
		t.Fatalf("diff cache contract mismatches:\n%s", strings.Join(failed, "\n"))
	}
}

func TestCreateProjectRejectsPathOutsideWorkspaceRoots(t *testing.T) {
	h := newHandlerHarness(t, &fakeGit{})
	if _, err := config.ValidateWorkspacePath([]string{h.root}, h.outside); err == nil {
		t.Fatalf("test setup: %q is inside workspace root %q", h.outside, h.root)
	}

	body, err := json.Marshal(map[string]any{
		"name":     "Outside",
		"root_id":  "ws-main",
		"path":     h.outside,
		"init_git": false,
	})
	if err != nil {
		t.Fatalf("encode body: %v", err)
	}
	rec := h.jsonRequest(http.MethodPost, "/api/v1/projects", string(body))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body: %s)", rec.Code, rec.Body.String())
	}
	problem := assertProblemResponse(t, rec, http.StatusForbidden)
	if problem.Code != "FORBIDDEN" {
		t.Errorf("problem.code = %q, want %q", problem.Code, "FORBIDDEN")
	}
	detail := strings.ToLower(problem.Detail + " " + problem.Title)
	if !strings.Contains(detail, "workspace") && !strings.Contains(problem.Detail, h.outside) {
		t.Errorf("problem detail %q does not describe the workspace path rejection", problem.Detail)
	}

	projects, _, err := h.fx.store.ListProjects(context.Background(), "", 50)
	if err != nil {
		t.Fatalf("list projects: %v", err)
	}
	for _, project := range projects {
		if project.Path == h.outside || project.Name == "Outside" {
			t.Fatalf("rejected project was stored: %+v", project)
		}
	}
}

func checkCapabilities(h *handlerHarness) error {
	rec := h.request(http.MethodGet, "/api/v1/capabilities", nil, "")
	if err := wantStatus(rec, http.StatusOK); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		return fmt.Errorf("json: %v (body: %s)", err, rec.Body.String())
	}
	for _, key := range []string{"agents", "providers", "skills", "forges"} {
		value, ok := raw[key]
		if !ok || len(value) == 0 || value[0] != '[' {
			return fmt.Errorf("%s must be a JSON array (body: %s)", key, rec.Body.String())
		}
	}
	var body struct {
		Agents []struct {
			ID string `json:"id"`
		} `json:"agents"`
		Providers []struct {
			ID string `json:"id"`
		} `json:"providers"`
		Skills []struct {
			Name string `json:"name"`
		} `json:"skills"`
		Forges []struct {
			Name string `json:"name"`
		} `json:"forges"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return fmt.Errorf("json: %v (body: %s)", err, rec.Body.String())
	}
	if !hasID(body.Agents, "claude-local") || !hasID(body.Providers, "ollama") || !hasName(body.Skills, "review") || !hasName(body.Forges, "gh") {
		return fmt.Errorf("capabilities = %+v, want claude-local, ollama, review, and gh", body)
	}
	return nil
}

func checkProjectList(h *handlerHarness) error {
	rec := h.request(http.MethodGet, "/api/v1/projects?limit=1", nil, "")
	page, err := decodeProjectPage(rec)
	if err != nil {
		return err
	}
	if len(page.Items) != 1 || page.Items[0].ID != "proj-new" || page.Items[0].Name != "New" || page.Items[0].Path != h.projectPath("proj-new") {
		return fmt.Errorf("first page = %+v, want proj-new", page.Items)
	}
	if page.NextCursor == "" {
		return fmt.Errorf("first page next_cursor is empty")
	}

	next := h.request(http.MethodGet, "/api/v1/projects?limit=1&cursor="+page.NextCursor, nil, "")
	second, err := decodeProjectPage(next)
	if err != nil {
		return err
	}
	if len(second.Items) != 1 || second.Items[0].ID != "proj-old" {
		return fmt.Errorf("second page = %+v, want proj-old", second.Items)
	}
	if second.NextCursor == "" {
		return fmt.Errorf("second page next_cursor is empty")
	}

	thirdRec := h.request(http.MethodGet, "/api/v1/projects?limit=1&cursor="+second.NextCursor, nil, "")
	third, err := decodeProjectPage(thirdRec)
	if err != nil {
		return err
	}
	if len(third.Items) == 0 || third.Items[0].ID != "proj-patch" {
		return fmt.Errorf("third page = %+v, want first item proj-patch", third.Items)
	}
	return nil
}

func checkCreateProject(h *handlerHarness) error {
	path := mkdirUnder(h.t, h.root, "created-proj")
	canonical, err := config.ValidateWorkspacePath([]string{h.root}, path)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"name":     "Created",
		"root_id":  "ws-main",
		"path":     canonical,
		"init_git": false,
	})
	if err != nil {
		return err
	}
	rec := h.jsonRequest(http.MethodPost, "/api/v1/projects", string(body))
	var decoded struct {
		Project struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Path   string `json:"path"`
			RootID string `json:"root_id"`
		} `json:"project"`
	}
	if err := wantJSON(rec, http.StatusCreated, &decoded); err != nil {
		return err
	}
	project := decoded.Project
	if project.ID == "" || project.Name != "Created" || project.Path != canonical || project.RootID != "ws-main" {
		return fmt.Errorf("project = %+v, want name Created path %s root_id ws-main", project, canonical)
	}
	stored, err := h.fx.store.GetProject(context.Background(), project.ID)
	if err != nil {
		return fmt.Errorf("stored project: %w", err)
	}
	if stored.Name != "Created" || stored.Path != canonical {
		return fmt.Errorf("stored project = %+v, want name Created path %s", stored, canonical)
	}
	return nil
}

func checkPatchProject(h *handlerHarness) error {
	next := mkdirUnder(h.t, h.root, "patch-after")
	canonical, err := config.ValidateWorkspacePath([]string{h.root}, next)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]string{"path": canonical})
	if err != nil {
		return err
	}
	rec := h.jsonRequest(http.MethodPatch, "/api/v1/projects/proj-patch", string(body))
	var decoded struct {
		Project struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"project"`
	}
	if err := wantJSON(rec, http.StatusOK, &decoded); err != nil {
		return err
	}
	if decoded.Project.ID != "proj-patch" || decoded.Project.Name != "Patch" || decoded.Project.Path != canonical {
		return fmt.Errorf("project = %+v, want id proj-patch name Patch path %s", decoded.Project, canonical)
	}
	stored, err := h.fx.store.GetProject(context.Background(), "proj-patch")
	if err != nil {
		return fmt.Errorf("stored project: %w", err)
	}
	if stored.Path != canonical {
		return fmt.Errorf("stored path = %q, want %q", stored.Path, canonical)
	}
	return nil
}

func checkDiffStat(h *handlerHarness) error {
	rec := h.request(http.MethodGet, "/api/v1/projects/proj-diff/diff?stat=1", nil, "")
	var body struct {
		Files []struct {
			Path      string `json:"path"`
			Additions int    `json:"additions"`
			Deletions int    `json:"deletions"`
		} `json:"files"`
	}
	if err := wantJSON(rec, http.StatusOK, &body); err != nil {
		return err
	}
	if len(body.Files) != 1 || body.Files[0].Path != diffStatPath || body.Files[0].Additions != diffStatAdditions || body.Files[0].Deletions != diffStatDeletions {
		return fmt.Errorf("files = %+v, want [{path:%s additions:%d deletions:%d}]", body.Files, diffStatPath, diffStatAdditions, diffStatDeletions)
	}
	return nil
}

func checkDiffFile(h *handlerHarness) error {
	rec := h.request(http.MethodGet, "/api/v1/projects/proj-diff/diff?file="+diffStatPath, nil, "")
	var body struct {
		Path      string `json:"path"`
		Hunk      string `json:"hunk"`
		Truncated bool   `json:"truncated"`
	}
	if err := wantJSON(rec, http.StatusOK, &body); err != nil {
		return err
	}
	if body.Path != diffStatPath || !strings.Contains(body.Hunk, diffHunkMarker) || !body.Truncated {
		return fmt.Errorf("file diff = %+v, want path %s truncated hunk containing %s", body, diffStatPath, diffHunkMarker)
	}
	return nil
}

func checkSessionList(h *handlerHarness) error {
	rec := h.request(http.MethodGet, "/api/v1/sessions?project_id=proj-sess&status=running&limit=1", nil, "")
	page, err := decodeSessionPage(rec)
	if err != nil {
		return err
	}
	if len(page.Items) != 1 || page.Items[0].ID != "sess-new" || page.Items[0].ProjectID != "proj-sess" || page.Items[0].Status != "running" {
		return fmt.Errorf("first page = %+v, want sess-new running", page.Items)
	}
	if page.NextCursor == "" {
		return fmt.Errorf("first page next_cursor is empty")
	}
	next := h.request(http.MethodGet, "/api/v1/sessions?project_id=proj-sess&status=running&limit=1&cursor="+page.NextCursor, nil, "")
	second, err := decodeSessionPage(next)
	if err != nil {
		return err
	}
	if len(second.Items) != 1 || second.Items[0].ID != "sess-old" || second.Items[0].Status != "running" {
		return fmt.Errorf("second page = %+v, want sess-old running", second.Items)
	}
	if second.NextCursor != "" {
		return fmt.Errorf("second page next_cursor = %q, want empty", second.NextCursor)
	}
	return nil
}

func checkCreateSession(h *handlerHarness) error {
	body, err := json.Marshal(map[string]any{
		"project_id":     "proj-live-create",
		"agent_id":       "agt",
		"model_id":       "m1",
		"use_worktree":   false,
		"initial_prompt": "build the handler",
	})
	if err != nil {
		return err
	}
	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions", string(body))
	var decoded struct {
		Session sessionJSON `json:"session"`
	}
	if err := wantJSON(rec, http.StatusCreated, &decoded); err != nil {
		return err
	}
	sess := decoded.Session
	if sess.ID == "" || sess.ProjectID != "proj-live-create" || sess.AgentID != "agt" || sess.ModelID != "m1" || sess.Status != string(agent.StateRunning) {
		return fmt.Errorf("session = %+v, want project proj-live-create agent agt model m1 status running", sess)
	}
	stored, err := h.fx.store.GetSession(context.Background(), sess.ID)
	if err != nil {
		return fmt.Errorf("stored session: %w", err)
	}
	if stored.ProjectID != "proj-live-create" || stored.Status != string(agent.StateRunning) {
		return fmt.Errorf("stored session = %+v, want running proj-live-create", stored)
	}
	return nil
}

func checkGetSession(h *handlerHarness) error {
	rec := h.request(http.MethodGet, "/api/v1/sessions/sess-get", nil, "")
	var body struct {
		Session          sessionJSON `json:"session"`
		LatestCheckpoint *struct {
			ID string `json:"id"`
		} `json:"latest_checkpoint"`
		PendingPermissions []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"pending_permissions"`
	}
	if err := wantJSON(rec, http.StatusOK, &body); err != nil {
		return err
	}
	if body.Session.ID != "sess-get" || body.Session.ProjectID != "proj-get" || body.Session.Status != "running" {
		return fmt.Errorf("session = %+v, want sess-get running", body.Session)
	}
	if body.LatestCheckpoint == nil || body.LatestCheckpoint.ID != "cp-get" {
		return fmt.Errorf("latest_checkpoint = %+v, want cp-get", body.LatestCheckpoint)
	}
	if len(body.PendingPermissions) != 1 || body.PendingPermissions[0].ID != "perm-get" || body.PendingPermissions[0].Status != "pending" {
		return fmt.Errorf("pending_permissions = %+v, want perm-get pending", body.PendingPermissions)
	}
	return nil
}

func checkSessionInput(h *handlerHarness) error {
	const text = "ship the patch"
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/sess-input/input", string(body))
	id, err := acceptedEventID(rec)
	if err != nil {
		return err
	}
	if err := requireStoredEvent(h.fx.store, "sess-input", id); err != nil {
		return err
	}
	inputs := h.provider.inputs("sess-input")
	if len(inputs) != 1 || inputs[0].Text != text {
		return fmt.Errorf("engine inputs = %+v, want %q", inputs, text)
	}
	return nil
}

func checkSessionAudioInput(h *handlerHarness) error {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="audio"; filename="clip.webm"`)
	header.Set("Content-Type", "audio/webm")
	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	if _, err := part.Write([]byte("fake-audio-bytes")); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	rec := h.request(http.MethodPost, "/api/v1/sessions/sess-audio/input", &buf, writer.FormDataContentType())
	id, err := acceptedEventID(rec)
	if err != nil {
		return err
	}
	return requireStoredEvent(h.fx.store, "sess-audio", id)
}

func checkResume(h *handlerHarness) error {
	body, err := json.Marshal(map[string]string{"override_prompt": "continue from the checkpoint"})
	if err != nil {
		return err
	}
	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/sess-resume/resume", string(body))
	var decoded struct {
		Session                 sessionJSON `json:"session"`
		ResumedFromCheckpointID string      `json:"resumed_from_checkpoint_id"`
	}
	if err := wantJSON(rec, http.StatusAccepted, &decoded); err != nil {
		return err
	}
	if decoded.Session.ID != "sess-resume" || decoded.Session.Status != string(agent.StateRunning) {
		return fmt.Errorf("session = %+v, want sess-resume running", decoded.Session)
	}
	if decoded.ResumedFromCheckpointID != "cp-resume" {
		return fmt.Errorf("resumed_from_checkpoint_id = %q, want cp-resume", decoded.ResumedFromCheckpointID)
	}
	return nil
}

func checkHandoff(h *handlerHarness) error {
	body, err := json.Marshal(map[string]string{
		"target_agent_id": "agt-target",
		"target_model_id": "m-target",
		"note":            "switch models",
	})
	if err != nil {
		return err
	}
	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/sess-handoff/handoff", string(body))
	var decoded struct {
		Session             sessionJSON `json:"session"`
		HandoffCheckpointID string      `json:"handoff_checkpoint_id"`
	}
	if err := wantJSON(rec, http.StatusAccepted, &decoded); err != nil {
		return err
	}
	if decoded.Session.ID != "sess-handoff" || decoded.Session.AgentID != "agt-target" || decoded.Session.ModelID != "m-target" || decoded.Session.Status != string(agent.StateRunning) {
		return fmt.Errorf("session = %+v, want agt-target m-target running", decoded.Session)
	}
	if decoded.HandoffCheckpointID != "cp-handoff" {
		return fmt.Errorf("handoff_checkpoint_id = %q, want cp-handoff", decoded.HandoffCheckpointID)
	}
	return nil
}

func checkPermissionReply(h *handlerHarness) error {
	body, err := json.Marshal(map[string]string{"decision": "allow"})
	if err != nil {
		return err
	}
	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/sess-perm/permission/perm-live", string(body))
	var decoded struct {
		PermissionID string `json:"permission_id"`
		Status       string `json:"status"`
	}
	if err := wantJSON(rec, http.StatusOK, &decoded); err != nil {
		return err
	}
	if decoded.PermissionID != "perm-live" || decoded.Status != "allow" {
		return fmt.Errorf("permission = %+v, want perm-live allow", decoded)
	}
	stored, err := h.fx.store.GetPermissionPrompt(context.Background(), "perm-live")
	if err != nil {
		return fmt.Errorf("stored permission: %w", err)
	}
	if stored.Status != "allow" {
		return fmt.Errorf("stored permission status = %q, want allow", stored.Status)
	}
	return nil
}

func checkStop(h *handlerHarness) error {
	rec := h.jsonRequest(http.MethodPost, "/api/v1/sessions/sess-stop/stop", "")
	var decoded struct {
		SessionID    string `json:"session_id"`
		Status       string `json:"status"`
		CheckpointID string `json:"checkpoint_id"`
	}
	if err := wantJSON(rec, http.StatusOK, &decoded); err != nil {
		return err
	}
	if decoded.SessionID != "sess-stop" || decoded.Status != string(agent.StatePausedResumable) || decoded.CheckpointID == "" {
		return fmt.Errorf("stop = %+v, want sess-stop paused_resumable with a checkpoint id", decoded)
	}
	cp, err := h.fx.store.LatestCheckpoint(context.Background(), "sess-stop")
	if err != nil {
		return fmt.Errorf("latest checkpoint: %w", err)
	}
	if cp.ID != decoded.CheckpointID {
		return fmt.Errorf("checkpoint_id = %q, want stored %q", decoded.CheckpointID, cp.ID)
	}
	return nil
}

type handlerHarness struct {
	t        *testing.T
	fx       *testRouterFixture
	eng      *session.SessionEngine
	provider *scriptedProvider
	root     string
	outside  string
	idem     atomic.Int64
}

func newHandlerHarness(t *testing.T, git vcs.VCS) *handlerHarness {
	t.Helper()
	root := t.TempDir()
	outside := t.TempDir()
	provider := newScriptedProvider()
	h := &handlerHarness{t: t, provider: provider, root: root, outside: outside}
	var eng *session.SessionEngine
	h.fx = newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		eng = session.NewSessionEngine(session.EngineConfig{
			Store:     cfg.Store,
			Worktrees: vcs.NewWorktreeManager(t.TempDir()),
			Leases:    vcs.NewWriterLease(),
			Providers: map[string]agent.AgentProvider{
				"agt":        provider,
				"agt-target": provider,
			},
			FlushInterval: session.DefaultFlushInterval,
		})
		deps := server.APIDeps{
			Store:          cfg.Store,
			Engine:         eng,
			WorkspaceRoots: []string{root},
			Git:            git,
			Agents: []config.AgentSpec{{
				ID:       "claude-local",
				Protocol: config.ProtocolACP,
				Command:  "claude",
			}},
			Providers: []config.ProviderSpec{{
				ID:      "ollama",
				BaseURL: "http://127.0.0.1:11434/v1",
				Models:  []string{"llama"},
			}},
			Skills: []skill.Skill{{
				Name:        "review",
				Description: "Review the diff",
				Path:        filepath.Join(root, "skills", "review.md"),
				Scope:       skill.ScopeProject,
			}},
			Forges: []discovery.ForgeStatus{{
				Name:          "gh",
				Path:          "/usr/bin/gh",
				Authenticated: true,
			}},
		}
		cfg.MountAPI = func(r chi.Router) {
			server.MountHandlers(r, deps)
		}
	})
	h.eng = eng
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	h.fx.pairDevice(t)
	return h
}

func (h *handlerHarness) projectPath(name string) string {
	return filepath.Join(h.root, name)
}

func (h *handlerHarness) request(method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest(method, "https://roam.tailnet.ts.net"+path, body)
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://roam.tailnet.ts.net")
		req.Header.Set(server.IdempotencyKeyHeader, fmt.Sprintf("idem-%d", h.idem.Add(1)))
	}
	if h.fx.cookie != nil {
		req.AddCookie(h.fx.cookie)
	}
	rec := httptest.NewRecorder()
	h.fx.router.ServeHTTP(rec, req)
	return rec
}

func (h *handlerHarness) jsonRequest(method, path, body string) *httptest.ResponseRecorder {
	h.t.Helper()
	buf := bytes.NewBufferString(body)
	return h.request(method, path, buf, "application/json")
}

func seedHandlerContracts(t *testing.T, h *handlerHarness) {
	t.Helper()
	ctx := context.Background()
	st := h.fx.store

	mustSeedProject(t, st, store.Project{ID: "proj-new", Name: "New", Path: mkdirUnder(t, h.root, "proj-new"), UpdatedAt: 2000})
	mustSeedProject(t, st, store.Project{ID: "proj-old", Name: "Old", Path: mkdirUnder(t, h.root, "proj-old"), UpdatedAt: 1000})
	mustSeedProject(t, st, store.Project{ID: "proj-patch", Name: "Patch", Path: mkdirUnder(t, h.root, "patch-before"), UpdatedAt: 50})
	mustSeedProject(t, st, store.Project{ID: "proj-diff", Name: "Diff", Path: mkdirUnder(t, h.root, "diff-repo"), VCSType: "git", UpdatedAt: 40})
	mustSeedProject(t, st, store.Project{ID: "proj-sess", Name: "Sessions", Path: mkdirUnder(t, h.root, "sess-root"), UpdatedAt: 30})
	mustSeedProject(t, st, store.Project{ID: "proj-get", Name: "Get", Path: mkdirUnder(t, h.root, "get-root"), UpdatedAt: 20})
	mustSeedProject(t, st, store.Project{ID: "proj-live-create", Name: "Live", Path: mkdirUnder(t, h.root, "live-create"), VCSType: "git", UpdatedAt: 19})
	mustSeedProject(t, st, store.Project{ID: "proj-input", Name: "Input", Path: mkdirUnder(t, h.root, "input-repo"), VCSType: "git", UpdatedAt: 18})
	mustSeedProject(t, st, store.Project{ID: "proj-audio", Name: "Audio", Path: mkdirUnder(t, h.root, "audio-repo"), VCSType: "git", UpdatedAt: 17})
	mustSeedProject(t, st, store.Project{ID: "proj-resume", Name: "Resume", Path: mkdirUnder(t, h.root, "resume-repo"), VCSType: "git", UpdatedAt: 16})
	mustSeedProject(t, st, store.Project{ID: "proj-handoff", Name: "Handoff", Path: mkdirUnder(t, h.root, "handoff-repo"), VCSType: "git", UpdatedAt: 15})
	mustSeedProject(t, st, store.Project{ID: "proj-perm", Name: "Perm", Path: mkdirUnder(t, h.root, "perm-repo"), VCSType: "git", UpdatedAt: 14})
	stopPath := mkdirUnder(t, h.root, "stop-repo")
	initGitRepoAt(t, stopPath)
	mustSeedProject(t, st, store.Project{ID: "proj-stop", Name: "Stop", Path: stopPath, VCSType: "git", UpdatedAt: 13})

	mustSeedSession(t, st, store.Session{ID: "sess-done", ProjectID: "proj-sess", AgentID: "agt", ModelID: "m1", Status: "completed", UpdatedAt: 5000})
	mustSeedSession(t, st, store.Session{ID: "sess-new", ProjectID: "proj-sess", AgentID: "agt", ModelID: "m1", Status: "running", UpdatedAt: 3000})
	mustSeedSession(t, st, store.Session{ID: "sess-old", ProjectID: "proj-sess", AgentID: "agt", ModelID: "m1", Status: "running", UpdatedAt: 2000})
	mustSeedSession(t, st, store.Session{ID: "sess-get", ProjectID: "proj-get", AgentID: "agt", ModelID: "m1", Status: "running", UpdatedAt: 10})
	if err := st.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-get",
		SessionID:             "sess-get",
		StepIndex:             1,
		SummaryBrief:          "paused for review",
		GitHeadSHA:            "abc123",
		UntrackedManifestJSON: "[]",
	}); err != nil {
		t.Fatalf("save checkpoint: %v", err)
	}
	if err := st.CreatePermissionPrompt(ctx, store.PermissionPrompt{
		ID:          "perm-get",
		SessionID:   "sess-get",
		ToolName:    "shell",
		PayloadJSON: `{"cmd":"ls"}`,
		Status:      "pending",
	}); err != nil {
		t.Fatalf("create permission: %v", err)
	}

	startSession(t, h.eng, "proj-input", "sess-input", "agt", "m1", "input")
	startSession(t, h.eng, "proj-audio", "sess-audio", "agt", "m1", "audio")
	startSession(t, h.eng, "proj-resume", "sess-resume", "agt", "m1", "resume the work")
	pauseLiveSession(t, h.eng, h.provider, "sess-resume")
	if err := st.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-resume",
		SessionID:             "sess-resume",
		StepIndex:             1,
		SummaryBrief:          "resume point",
		GitHeadSHA:            "def456",
		UntrackedManifestJSON: "[]",
	}); err != nil {
		t.Fatalf("save resume checkpoint: %v", err)
	}
	startSession(t, h.eng, "proj-handoff", "sess-handoff", "agt", "m1", "handoff the work")
	pauseLiveSession(t, h.eng, h.provider, "sess-handoff")
	if err := st.SaveCheckpoint(ctx, store.Checkpoint{
		ID:                    "cp-handoff",
		SessionID:             "sess-handoff",
		StepIndex:             1,
		SummaryBrief:          "handoff point",
		GitHeadSHA:            "fed789",
		UntrackedManifestJSON: "[]",
	}); err != nil {
		t.Fatalf("save handoff checkpoint: %v", err)
	}
	startSession(t, h.eng, "proj-perm", "sess-perm", "agt", "m1", "needs permission")
	if err := st.CreatePermissionPrompt(ctx, store.PermissionPrompt{
		ID:          "perm-live",
		SessionID:   "sess-perm",
		ToolName:    "shell",
		PayloadJSON: `{"cmd":"ls"}`,
		Status:      "pending",
	}); err != nil {
		t.Fatalf("create live permission: %v", err)
	}
	startSession(t, h.eng, "proj-stop", "sess-stop", "agt", "m1", "stop me")
}

type projectItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type projectPage struct {
	Items      []projectItem
	NextCursor string
}

type sessionJSON struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	AgentID   string `json:"agent_id"`
	ModelID   string `json:"model_id"`
	Status    string `json:"status"`
}

type sessionPage struct {
	Items      []sessionJSON
	NextCursor string
}

func decodeProjectPage(rec *httptest.ResponseRecorder) (projectPage, error) {
	if err := wantStatus(rec, http.StatusOK); err != nil {
		return projectPage{}, err
	}
	items, cursor, err := decodePage[projectItem](rec.Body.Bytes())
	if err != nil {
		return projectPage{}, err
	}
	return projectPage{Items: items, NextCursor: cursor}, nil
}

func decodeSessionPage(rec *httptest.ResponseRecorder) (sessionPage, error) {
	if err := wantStatus(rec, http.StatusOK); err != nil {
		return sessionPage{}, err
	}
	items, cursor, err := decodePage[sessionJSON](rec.Body.Bytes())
	if err != nil {
		return sessionPage{}, err
	}
	return sessionPage{Items: items, NextCursor: cursor}, nil
}

func decodePage[T any](raw []byte) ([]T, string, error) {
	var body struct {
		Items      []T     `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, "", fmt.Errorf("json: %v (body: %s)", err, raw)
	}
	if body.NextCursor == nil {
		return nil, "", fmt.Errorf("missing next_cursor (body: %s)", raw)
	}
	if body.Items == nil {
		return nil, "", fmt.Errorf("items must be an array (body: %s)", raw)
	}
	return body.Items, *body.NextCursor, nil
}

func wantStatus(rec *httptest.ResponseRecorder, status int) error {
	if rec.Code != status {
		return fmt.Errorf("status = %d, want %d (body: %s)", rec.Code, status, rec.Body.String())
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/json") || strings.Contains(ct, "problem+json") {
		return fmt.Errorf("Content-Type = %q, want application/json (body: %s)", ct, rec.Body.String())
	}
	return nil
}

func wantJSON(rec *httptest.ResponseRecorder, status int, dest any) error {
	if err := wantStatus(rec, status); err != nil {
		return err
	}
	if err := json.Unmarshal(rec.Body.Bytes(), dest); err != nil {
		return fmt.Errorf("json: %v (body: %s)", err, rec.Body.String())
	}
	return nil
}

func acceptedEventID(rec *httptest.ResponseRecorder) (int64, error) {
	if err := wantStatus(rec, http.StatusAccepted); err != nil {
		return 0, err
	}
	var body struct {
		AcceptedEventID json.RawMessage `json:"accepted_event_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return 0, fmt.Errorf("json: %v (body: %s)", err, rec.Body.String())
	}
	if len(body.AcceptedEventID) == 0 || body.AcceptedEventID[0] == '"' {
		return 0, fmt.Errorf("accepted_event_id must be a JSON number (body: %s)", rec.Body.String())
	}
	var id int64
	if err := json.Unmarshal(body.AcceptedEventID, &id); err != nil || id <= 0 {
		return 0, fmt.Errorf("accepted_event_id = %s, want a positive integer", body.AcceptedEventID)
	}
	return id, nil
}

func requireStoredEvent(st store.Store, sessionID string, id int64) error {
	events, err := st.ListEventsAfter(context.Background(), sessionID, id-1, 50)
	if err != nil {
		return err
	}
	for _, ev := range events {
		if ev.ID == id && ev.SessionID == sessionID {
			return nil
		}
	}
	return fmt.Errorf("accepted_event_id %d was not stored for session %s", id, sessionID)
}

func diffStatBody(body string) bool {
	return strings.Contains(body, `"`+diffStatPath+`"`) && strings.Contains(body, `"additions"`)
}

func hasID(items []struct {
	ID string `json:"id"`
}, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func hasName(items []struct {
	Name string `json:"name"`
}, name string) bool {
	for _, item := range items {
		if item.Name == name {
			return true
		}
	}
	return false
}

func mustSeedProject(t *testing.T, st store.Store, project store.Project) {
	t.Helper()
	if err := st.CreateProject(context.Background(), project); err != nil {
		t.Fatalf("seed project %s: %v", project.ID, err)
	}
}

func mustSeedSession(t *testing.T, st store.Store, sess store.Session) {
	t.Helper()
	if err := st.CreateSession(context.Background(), sess); err != nil {
		t.Fatalf("seed session %s: %v", sess.ID, err)
	}
}

func startSession(t *testing.T, eng *session.SessionEngine, projectID, sessionID, agentID, modelID, prompt string) {
	t.Helper()
	useWorktree := false
	_, err := eng.Create(context.Background(), session.CreateRequest{
		SessionID:     sessionID,
		ProjectID:     projectID,
		AgentID:       agentID,
		ModelID:       modelID,
		InitialPrompt: prompt,
		UseWorktree:   &useWorktree,
	})
	if err != nil {
		t.Fatalf("start session %s: %v", sessionID, err)
	}
}

func pauseLiveSession(t *testing.T, eng *session.SessionEngine, provider *scriptedProvider, sessionID string) {
	t.Helper()
	sub, unsub, err := eng.Subscribe(sessionID)
	if err != nil {
		t.Fatalf("subscribe %s: %v", sessionID, err)
	}
	defer unsub()
	if err := provider.emit(sessionID, agent.AgentEvent{
		Type:   agent.EventStatus,
		Status: &agent.Status{State: agent.StatePausedResumable},
	}); err != nil {
		t.Fatalf("emit pause %s: %v", sessionID, err)
	}
	waitSessionStatus(t, eng, sessionID, string(agent.StatePausedResumable))
	provider.closeEvents(sessionID)
	for range sub {
	}
}

func waitSessionStatus(t *testing.T, eng *session.SessionEngine, sessionID, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		sess, err := eng.Get(context.Background(), sessionID)
		if err == nil {
			last = sess.Status
			if last == want {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("session %s status = %q, want %q", sessionID, last, want)
}

func mkdirUnder(t *testing.T, root, name string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	return path
}

func initGitRepoAt(t *testing.T, dir string) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Roam Test",
			"GIT_AUTHOR_EMAIL=test@roam.local",
			"GIT_COMMITTER_NAME=Roam Test",
			"GIT_COMMITTER_EMAIL=test@roam.local",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# repo\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	run("add", "README.md")
	run("commit", "-m", "initial")
}

type fakeGit struct {
	mu            sync.Mutex
	diffStatCalls int
	onDiffStat    func()
	stat          []vcs.FileDiffStat
	file          vcs.FileDiff
}

func (g *fakeGit) calls() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.diffStatCalls
}

func (g *fakeGit) Status(context.Context, string) (vcs.StatusResult, error) {
	return vcs.StatusResult{}, nil
}

func (g *fakeGit) DiffStat(context.Context, string) ([]vcs.FileDiffStat, error) {
	g.mu.Lock()
	g.diffStatCalls++
	hook := g.onDiffStat
	stat := append([]vcs.FileDiffStat(nil), g.stat...)
	g.mu.Unlock()
	if hook != nil {
		hook()
	}
	return stat, nil
}

func (g *fakeGit) DiffFile(context.Context, string, string, int) (vcs.FileDiff, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.file, nil
}

func (g *fakeGit) ReadBlob(context.Context, string, string, string, int) (vcs.BlobResult, error) {
	return vcs.BlobResult{}, nil
}

func (g *fakeGit) Commit(context.Context, string, string, []string) (string, error) {
	return "", nil
}

func (g *fakeGit) Push(context.Context, string, string, string) error { return nil }

func (g *fakeGit) Revert(context.Context, string, []string) error { return nil }

func (g *fakeGit) HeadSHA(context.Context, string) (string, error) { return "", nil }

type scriptedSession struct {
	events chan agent.AgentEvent
	inputs []agent.Input
	closed bool
}

type scriptedProvider struct {
	mu       sync.Mutex
	sessions map[string]*scriptedSession
}

func newScriptedProvider() *scriptedProvider {
	return &scriptedProvider{sessions: make(map[string]*scriptedSession)}
}

func (p *scriptedProvider) StartSession(_ context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs := &scriptedSession{events: make(chan agent.AgentEvent, 8)}
	p.sessions[req.SessionID] = fs
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: "native-" + req.SessionID,
		Events:          fs.events,
	}, nil
}

func (p *scriptedProvider) SendInput(_ context.Context, sessionID string, input agent.Input) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs, ok := p.sessions[sessionID]
	if !ok {
		return fmt.Errorf("scripted provider: unknown session %q", sessionID)
	}
	fs.inputs = append(fs.inputs, input)
	return nil
}

func (p *scriptedProvider) Resume(_ context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs := &scriptedSession{events: make(chan agent.AgentEvent, 8)}
	p.sessions[req.SessionID] = fs
	native := req.NativeSessionID
	if native == "" {
		native = "native-" + req.SessionID
	}
	return &agent.SessionHandle{
		SessionID:       req.SessionID,
		NativeSessionID: native,
		Events:          fs.events,
	}, nil
}

func (p *scriptedProvider) RespondPermission(context.Context, string, agent.PermissionReply) error {
	return nil
}

func (p *scriptedProvider) Stop(_ context.Context, sessionID string) error {
	p.closeEvents(sessionID)
	return nil
}

func (p *scriptedProvider) emit(sessionID string, ev agent.AgentEvent) error {
	p.mu.Lock()
	fs, ok := p.sessions[sessionID]
	p.mu.Unlock()
	if !ok {
		return fmt.Errorf("scripted provider: session %q not started", sessionID)
	}
	ev.SessionID = sessionID
	fs.events <- ev
	return nil
}

func (p *scriptedProvider) closeEvents(sessionID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs, ok := p.sessions[sessionID]
	if !ok || fs.closed {
		return
	}
	fs.closed = true
	close(fs.events)
}

func (p *scriptedProvider) inputs(sessionID string) []agent.Input {
	p.mu.Lock()
	defer p.mu.Unlock()
	fs, ok := p.sessions[sessionID]
	if !ok {
		return nil
	}
	out := make([]agent.Input, len(fs.inputs))
	copy(out, fs.inputs)
	return out
}
