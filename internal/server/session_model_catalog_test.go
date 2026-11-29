package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/server"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
	"github.com/go-chi/chi/v5"
)

const (
	catalogAgentID    = "catalog-agent"
	catalogEmptyID    = "catalog-empty"
	catalogProviderID = "catalog-provider"
	modelA            = "m-a"
	modelB            = "m-b"
	modelOther        = "m-other"
	modelProvider     = "m-p"
)

// catalog-agent, catalog-empty, and catalog-provider are configured catalog
// entries. agt and agt-target stay unconfigured engine doubles in handlers_test.go.
func TestSessionModelCatalog(t *testing.T) {
	h := newSessionModelCatalogHarness(t)

	t.Run("create accepts a model the agent provides", func(t *testing.T) {
		before := h.agents.snapshot()
		rec := h.create(t, "proj-accept", catalogAgentID, modelA)
		sess := decodeCreatedSession(t, rec)
		if sess.AgentID != catalogAgentID || sess.ModelID != modelA || sess.Status != string(agent.StateRunning) {
			t.Fatalf("session = %+v, want agent %s model %s status %s", sess, catalogAgentID, modelA, agent.StateRunning)
		}
		after := h.agents.snapshot()
		if after.starts != before.starts+1 {
			t.Fatalf("provider starts = %d, want %d", after.starts, before.starts+1)
		}
	})

	t.Run("create rejects a model the agent does not provide", func(t *testing.T) {
		before := h.agents.snapshot()
		rec := h.create(t, "proj-reject", catalogAgentID, modelOther)
		h.wantCreateRejected(t, rec, h.agents, before, modelOther, catalogAgentID)
	})

	t.Run("empty resolved list rejects every model", func(t *testing.T) {
		before := h.empty.snapshot()
		rec := h.create(t, "proj-empty", catalogEmptyID, modelA)
		h.wantCreateRejected(t, rec, h.empty, before, modelA, catalogEmptyID)
	})

	t.Run("provider-only id accepts one of its models", func(t *testing.T) {
		before := h.providerOnly.snapshot()
		rec := h.create(t, "proj-provider-ok", catalogProviderID, modelProvider)
		sess := decodeCreatedSession(t, rec)
		if sess.AgentID != catalogProviderID || sess.ModelID != modelProvider || sess.Status != string(agent.StateRunning) {
			t.Fatalf("session = %+v, want agent %s model %s status %s", sess, catalogProviderID, modelProvider, agent.StateRunning)
		}
		after := h.providerOnly.snapshot()
		if after.starts != before.starts+1 {
			t.Fatalf("provider starts = %d, want %d", after.starts, before.starts+1)
		}
	})

	t.Run("provider-only id rejects a model outside its list", func(t *testing.T) {
		before := h.providerOnly.snapshot()
		rec := h.create(t, "proj-provider-bad", catalogProviderID, modelOther)
		h.wantCreateRejected(t, rec, h.providerOnly, before, modelOther, catalogProviderID)
	})

	t.Run("handoff accepts a listed target model", func(t *testing.T) {
		id := h.pausedSession(t, "proj-handoff-ok")
		before := h.agents.snapshot()
		rec := h.handoff(t, id, catalogAgentID, modelB)
		sess := decodeHandoffSession(t, rec)
		if sess.ID != id || sess.AgentID != catalogAgentID || sess.ModelID != modelB || sess.Status != string(agent.StateRunning) {
			t.Fatalf("session = %+v, want %s agent %s model %s status %s", sess, id, catalogAgentID, modelB, agent.StateRunning)
		}
		after := h.agents.snapshot()
		if after.starts+after.resumes != before.starts+before.resumes+1 {
			t.Fatalf("provider calls = %+v, want one more start or resume than %+v", after, before)
		}
	})

	t.Run("handoff rejects an unlisted target model", func(t *testing.T) {
		id := h.pausedSession(t, "proj-handoff-bad")
		before := h.agents.snapshot()
		rec := h.handoff(t, id, catalogAgentID, modelOther)
		h.wantHandoffRejected(t, rec, id, before)
	})
}

type catalogCalls struct {
	starts  int
	resumes int
}

type catalogProvider struct {
	*scriptedProvider
	mu    sync.Mutex
	calls catalogCalls
}

func newCatalogProvider() *catalogProvider {
	return &catalogProvider{scriptedProvider: newScriptedProvider()}
}

func (p *catalogProvider) StartSession(ctx context.Context, req agent.StartRequest) (*agent.SessionHandle, error) {
	handle, err := p.scriptedProvider.StartSession(ctx, req)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.calls.starts++
	p.mu.Unlock()
	return handle, nil
}

func (p *catalogProvider) Resume(ctx context.Context, req agent.ResumeRequest) (*agent.SessionHandle, error) {
	handle, err := p.scriptedProvider.Resume(ctx, req)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.calls.resumes++
	p.mu.Unlock()
	return handle, nil
}

func (p *catalogProvider) snapshot() catalogCalls {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

type catalogHarness struct {
	fx           *testRouterFixture
	eng          *session.SessionEngine
	agents       *catalogProvider
	empty        *catalogProvider
	providerOnly *catalogProvider
	root         string
	idem         atomic.Int64
}

func newSessionModelCatalogHarness(t *testing.T) *catalogHarness {
	t.Helper()
	root := t.TempDir()
	agents := newCatalogProvider()
	empty := newCatalogProvider()
	providerOnly := newCatalogProvider()
	h := &catalogHarness{
		agents:       agents,
		empty:        empty,
		providerOnly: providerOnly,
		root:         root,
	}
	var eng *session.SessionEngine
	h.fx = newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		eng = session.NewSessionEngine(session.EngineConfig{
			Store:         cfg.Store,
			Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
			Leases:        vcs.NewWriterLease(),
			FlushInterval: session.DefaultFlushInterval,
			Providers: map[string]agent.AgentProvider{
				catalogAgentID:    agents,
				catalogEmptyID:    empty,
				catalogProviderID: providerOnly,
			},
		})
		cfg.MountAPI = func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:          cfg.Store,
				Engine:         eng,
				WorkspaceRoots: []string{root},
				Agents: []config.AgentSpec{
					{
						ID:       catalogAgentID,
						Protocol: config.ProtocolACP,
						Command:  "catalog-agent",
						Models:   []string{modelA, modelB},
					},
					{
						ID:       catalogEmptyID,
						Protocol: config.ProtocolACP,
						Command:  "catalog-empty",
						Models:   []string{},
					},
				},
				Providers: []config.ProviderSpec{{
					ID:      catalogProviderID,
					BaseURL: "http://127.0.0.1:11434/v1",
					Models:  []string{modelProvider},
				}},
			})
		}
	})
	h.eng = eng
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	h.fx.pairDevice(t)
	return h
}

func (h *catalogHarness) create(t *testing.T, projectID, agentID, modelID string) *httptest.ResponseRecorder {
	t.Helper()
	mustSeedProject(t, h.fx.store, store.Project{
		ID:      projectID,
		Name:    projectID,
		Path:    mkdirUnder(t, h.root, projectID),
		VCSType: "git",
	})
	return h.json(t, http.MethodPost, "/api/v1/sessions", map[string]any{
		"project_id":     projectID,
		"agent_id":       agentID,
		"model_id":       modelID,
		"use_worktree":   false,
		"initial_prompt": "catalog check",
	})
}

func (h *catalogHarness) pausedSession(t *testing.T, projectID string) string {
	t.Helper()
	rec := h.create(t, projectID, catalogAgentID, modelA)
	sess := decodeCreatedSession(t, rec)
	pauseLiveSession(t, h.eng, h.agents.scriptedProvider, sess.ID)
	return sess.ID
}

func (h *catalogHarness) handoff(t *testing.T, sessionID, agentID, modelID string) *httptest.ResponseRecorder {
	t.Helper()
	return h.json(t, http.MethodPost, "/api/v1/sessions/"+sessionID+"/handoff", map[string]string{
		"target_agent_id": agentID,
		"target_model_id": modelID,
		"note":            "switch models",
	})
}

func (h *catalogHarness) json(t *testing.T, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return h.request(t, method, path, bytes.NewReader(body), "application/json")
}

func (h *catalogHarness) request(t *testing.T, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "https://roam.tailnet.ts.net"+path, body)
	req.RemoteAddr = "100.64.0.2:44321"
	req.Host = "roam.tailnet.ts.net"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://roam.tailnet.ts.net")
		req.Header.Set(server.IdempotencyKeyHeader, fmt.Sprintf("catalog-idem-%d", h.idem.Add(1)))
	}
	if h.fx.cookie != nil {
		req.AddCookie(h.fx.cookie)
	}
	rec := httptest.NewRecorder()
	h.fx.router.ServeHTTP(rec, req)
	return rec
}

func (h *catalogHarness) getSession(t *testing.T, id string) sessionJSON {
	t.Helper()
	rec := h.request(t, http.MethodGet, "/api/v1/sessions/"+id, nil, "")
	var body struct {
		Session sessionJSON `json:"session"`
	}
	if err := wantJSON(rec, http.StatusOK, &body); err != nil {
		t.Fatal(err)
	}
	return body.Session
}

func (h *catalogHarness) wantCreateRejected(t *testing.T, rec *httptest.ResponseRecorder, prov *catalogProvider, before catalogCalls, modelID, agentID string) {
	t.Helper()
	after := prov.snapshot()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 problem+json BAD_REQUEST; provider starts %d -> %d; body: %s",
			rec.Code, before.starts, after.starts, rec.Body.String())
	}
	wantModelNotProvided(t, rec, modelID, agentID)
	if after != before {
		t.Fatalf("provider calls = %+v, want %+v; rejected model must not start the provider", after, before)
	}
}

func (h *catalogHarness) wantHandoffRejected(t *testing.T, rec *httptest.ResponseRecorder, sessionID string, before catalogCalls) {
	t.Helper()
	after := h.agents.snapshot()
	if rec.Code != http.StatusBadRequest {
		got := h.getSession(t, sessionID)
		t.Fatalf("status = %d, want 400 problem+json BAD_REQUEST without switching the session; session agent=%s model=%s status=%s; provider starts %d -> %d resumes %d -> %d; body: %s",
			rec.Code, got.AgentID, got.ModelID, got.Status, before.starts, after.starts, before.resumes, after.resumes, rec.Body.String())
	}
	wantModelNotProvided(t, rec, modelOther, catalogAgentID)
	got := h.getSession(t, sessionID)
	if got.ID != sessionID || got.AgentID != catalogAgentID || got.ModelID != modelA || got.Status != string(agent.StatePausedResumable) {
		t.Fatalf("session = %+v, want id %s agent %s model %s status %s", got, sessionID, catalogAgentID, modelA, agent.StatePausedResumable)
	}
	if after != before {
		t.Fatalf("provider calls = %+v, want %+v; rejected handoff must not call the provider", after, before)
	}
}

func wantModelNotProvided(t *testing.T, rec *httptest.ResponseRecorder, modelID, agentID string) {
	t.Helper()
	problem := assertProblemResponse(t, rec, http.StatusBadRequest)
	if problem.Code != "BAD_REQUEST" {
		t.Errorf("problem.code = %q, want BAD_REQUEST", problem.Code)
	}
	if !strings.Contains(problem.Detail, modelID) || !strings.Contains(problem.Detail, agentID) || !strings.Contains(problem.Detail, "not one that agent") || !strings.Contains(problem.Detail, "provides") {
		t.Errorf("detail = %q, want it to say %s is not one that agent %s provides", problem.Detail, modelID, agentID)
	}
}

func decodeCreatedSession(t *testing.T, rec *httptest.ResponseRecorder) sessionJSON {
	t.Helper()
	var decoded struct {
		Session sessionJSON `json:"session"`
	}
	if err := wantJSON(rec, http.StatusCreated, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded.Session
}

func decodeHandoffSession(t *testing.T, rec *httptest.ResponseRecorder) sessionJSON {
	t.Helper()
	var decoded struct {
		Session             sessionJSON `json:"session"`
		HandoffCheckpointID string      `json:"handoff_checkpoint_id"`
	}
	if err := wantJSON(rec, http.StatusAccepted, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded.Session
}
