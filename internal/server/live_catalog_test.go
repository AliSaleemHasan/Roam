package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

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

type capabilitiesPayload struct {
	Agents []struct {
		ID     string   `json:"id"`
		Models []string `json:"models"`
	} `json:"agents"`
	Providers []struct {
		ID      string   `json:"id"`
		BaseURL string   `json:"base_url"`
		Models  []string `json:"models"`
	} `json:"providers"`
	Skills []skill.Skill `json:"skills"`
	Forges []struct {
		Name          string `json:"name"`
		Path          string `json:"path"`
		Authenticated bool   `json:"authenticated"`
	} `json:"forges"`
}

func TestLiveCatalogUpdatesCapabilitiesAndModelValidation(t *testing.T) {
	const (
		agentID    = "live-agent"
		addedID    = "live-added"
		providerID = "live-provider"
		modelV1    = "model-v1"
		modelV2    = "model-v2"
		modelAdded = "model-added"
		provModel1 = "prov-v1"
		provModel2 = "prov-v2"
	)

	root := t.TempDir()
	agentProv := newCatalogProvider()
	addedProv := newCatalogProvider()
	catalog := server.NewLiveCatalog(server.CatalogSnapshot{
		Agents: []config.AgentSpec{{
			ID:       agentID,
			Protocol: config.ProtocolACP,
			Command:  agentID,
			Models:   []string{modelV1},
		}},
		Providers: []config.ProviderSpec{{
			ID:      providerID,
			BaseURL: "http://127.0.0.1:11434/v1",
			Models:  []string{provModel1},
		}},
		Skills: []skill.Skill{{
			Name:        "skill-v1",
			Description: "initial skill",
		}},
		Forges: []discovery.ForgeStatus{{
			Name:          "gh",
			Path:          "/usr/bin/gh",
			Authenticated: false,
		}},
	})

	var eng *session.SessionEngine
	fx := newTestRouterFixture(t, func(cfg *server.RouterConfig) {
		eng = session.NewSessionEngine(session.EngineConfig{
			Store:         cfg.Store,
			Worktrees:     vcs.NewWorktreeManager(t.TempDir()),
			Leases:        vcs.NewWriterLease(),
			FlushInterval: session.DefaultFlushInterval,
			Providers: map[string]agent.AgentProvider{
				agentID: agentProv,
				addedID: addedProv,
			},
		})
		cfg.MountAPI = func(r chi.Router) {
			server.MountHandlers(r, server.APIDeps{
				Store:          cfg.Store,
				Engine:         eng,
				WorkspaceRoots: []string{root},
				Catalog:        catalog,
			})
		}
	})
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	fx.pairDevice(t)

	var idem atomic.Int64
	doRequest := func(t *testing.T, method, path string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		var body io.Reader
		contentType := ""
		if payload != nil {
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatalf("marshal payload: %v", err)
			}
			body = bytes.NewReader(raw)
			contentType = "application/json"
		}
		req := httptest.NewRequest(method, "https://roam.tailnet.ts.net"+path, body)
		req.RemoteAddr = "100.64.0.2:44321"
		req.Host = "roam.tailnet.ts.net"
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if method != http.MethodGet {
			req.Header.Set("Origin", "https://roam.tailnet.ts.net")
			req.Header.Set(server.IdempotencyKeyHeader, fmt.Sprintf("live-cat-%d", idem.Add(1)))
		}
		if fx.cookie != nil {
			req.AddCookie(fx.cookie)
		}
		rec := httptest.NewRecorder()
		fx.router.ServeHTTP(rec, req)
		return rec
	}

	getCapabilities := func(t *testing.T) capabilitiesPayload {
		t.Helper()
		rec := doRequest(t, http.MethodGet, "/api/v1/capabilities", nil)
		var out capabilitiesPayload
		if err := wantJSON(rec, http.StatusOK, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	createSession := func(t *testing.T, projectID, aID, mID string) *httptest.ResponseRecorder {
		t.Helper()
		mustSeedProject(t, fx.store, store.Project{
			ID:      projectID,
			Name:    projectID,
			Path:    mkdirUnder(t, root, projectID),
			VCSType: "git",
		})
		return doRequest(t, http.MethodPost, "/api/v1/sessions", map[string]any{
			"project_id":     projectID,
			"agent_id":       aID,
			"model_id":       mID,
			"use_worktree":   false,
			"initial_prompt": "live catalog check",
		})
	}

	// Verify initial capabilities and validation before update.
	initial := getCapabilities(t)
	if len(initial.Agents) != 1 || initial.Agents[0].ID != agentID || !slices.Equal(initial.Agents[0].Models, []string{modelV1}) {
		t.Fatalf("initial agents = %+v, want [%s:%v]", initial.Agents, agentID, []string{modelV1})
	}
	if len(initial.Providers) != 1 || initial.Providers[0].ID != providerID || !slices.Equal(initial.Providers[0].Models, []string{provModel1}) {
		t.Fatalf("initial providers = %+v, want [%s:%v]", initial.Providers, providerID, []string{provModel1})
	}
	if len(initial.Skills) != 1 || initial.Skills[0].Name != "skill-v1" {
		t.Fatalf("initial skills = %+v, want [skill-v1]", initial.Skills)
	}
	if len(initial.Forges) != 1 || initial.Forges[0].Name != "gh" || initial.Forges[0].Authenticated {
		t.Fatalf("initial forges = %+v, want unauthenticated gh", initial.Forges)
	}

	rec := createSession(t, "proj-before-update-bad", agentID, modelV2)
	wantModelNotProvided(t, rec, modelV2, agentID)

	rec = createSession(t, "proj-handoff", agentID, modelV1)
	sess := decodeCreatedSession(t, rec)
	pauseLiveSession(t, eng, agentProv.scriptedProvider, sess.ID)

	rec = doRequest(t, http.MethodPost, "/api/v1/sessions/"+sess.ID+"/handoff", map[string]string{
		"target_agent_id": agentID,
		"target_model_id": modelV2,
		"note":            "before update",
	})
	wantModelNotProvided(t, rec, modelV2, agentID)

	// Update the live catalog and mutate caller slices afterwards to ensure defensive cloning.
	updatedAgents := []config.AgentSpec{
		{
			ID:       agentID,
			Protocol: config.ProtocolACP,
			Command:  agentID,
			Models:   []string{modelV2},
		},
		{
			ID:       addedID,
			Protocol: config.ProtocolACP,
			Command:  addedID,
			Models:   []string{modelAdded},
		},
	}
	updatedProviders := []config.ProviderSpec{{
		ID:      providerID,
		BaseURL: "http://127.0.0.1:11434/v1",
		Models:  []string{provModel2},
	}}
	updatedSkills := []skill.Skill{{
		Name:        "skill-v2",
		Description: "reloaded skill",
	}}
	updatedForges := []discovery.ForgeStatus{{
		Name:          "gh",
		Path:          "/usr/bin/gh",
		Authenticated: true,
	}}
	catalog.Update(server.CatalogSnapshot{
		Agents:    updatedAgents,
		Providers: updatedProviders,
		Skills:    updatedSkills,
		Forges:    updatedForges,
	})
	updatedAgents[0].Models[0] = "mutated-model"
	updatedProviders[0].Models[0] = "mutated-provider"
	updatedSkills[0].Name = "mutated-skill"
	updatedForges[0].Authenticated = false

	// Capabilities must immediately reflect the updated snapshot.
	after := getCapabilities(t)
	if len(after.Agents) != 2 || after.Agents[0].ID != agentID || !slices.Equal(after.Agents[0].Models, []string{modelV2}) ||
		after.Agents[1].ID != addedID || !slices.Equal(after.Agents[1].Models, []string{modelAdded}) {
		t.Fatalf("updated agents = %+v, want [%s:%v %s:%v]", after.Agents, agentID, []string{modelV2}, addedID, []string{modelAdded})
	}
	if len(after.Providers) != 1 || !slices.Equal(after.Providers[0].Models, []string{provModel2}) {
		t.Fatalf("updated providers = %+v, want [%s:%v]", after.Providers, providerID, []string{provModel2})
	}
	if len(after.Skills) != 1 || after.Skills[0].Name != "skill-v2" {
		t.Fatalf("updated skills = %+v, want [skill-v2]", after.Skills)
	}
	if len(after.Forges) != 1 || !after.Forges[0].Authenticated {
		t.Fatalf("updated forges = %+v, want authenticated gh", after.Forges)
	}

	// Session creation must now accept modelV2 and reject the removed modelV1.
	rec = createSession(t, "proj-after-update-old", agentID, modelV1)
	wantModelNotProvided(t, rec, modelV1, agentID)

	rec = createSession(t, "proj-after-update-new", agentID, modelV2)
	created := decodeCreatedSession(t, rec)
	if created.AgentID != agentID || created.ModelID != modelV2 || created.Status != string(agent.StateRunning) {
		t.Fatalf("created session = %+v, want agent %s model %s running", created, agentID, modelV2)
	}

	// Handoff must now accept modelV2.
	rec = doRequest(t, http.MethodPost, "/api/v1/sessions/"+sess.ID+"/handoff", map[string]string{
		"target_agent_id": agentID,
		"target_model_id": modelV2,
		"note":            "after update",
	})
	handedOff := decodeHandoffSession(t, rec)
	if handedOff.ID != sess.ID || handedOff.AgentID != agentID || handedOff.ModelID != modelV2 || handedOff.Status != string(agent.StateRunning) {
		t.Fatalf("handoff session = %+v, want id %s agent %s model %s running", handedOff, sess.ID, agentID, modelV2)
	}
}

func TestLiveCatalogConcurrentReadsAndUpdates(t *testing.T) {
	snapA := server.CatalogSnapshot{
		Agents: []config.AgentSpec{{
			ID:       "agent-a",
			Protocol: config.ProtocolACP,
			Command:  "agent-a",
			Models:   []string{"m-a"},
		}},
		Providers: []config.ProviderSpec{{
			ID:      "prov-a",
			BaseURL: "http://127.0.0.1:11434/v1",
			Models:  []string{"m-a"},
		}},
		Skills: []skill.Skill{{Name: "skill-a"}},
		Forges: []discovery.ForgeStatus{{Name: "gh", Authenticated: false}},
	}
	snapB := server.CatalogSnapshot{
		Agents: []config.AgentSpec{{
			ID:       "agent-b",
			Protocol: config.ProtocolACP,
			Command:  "agent-b",
			Models:   []string{"m-b"},
		}},
		Providers: []config.ProviderSpec{{
			ID:      "prov-b",
			BaseURL: "http://127.0.0.1:1234/v1",
			Models:  []string{"m-b"},
		}},
		Skills: []skill.Skill{{Name: "skill-b"}},
		Forges: []discovery.ForgeStatus{{Name: "glab", Authenticated: true}},
	}

	catalog := server.NewLiveCatalog(snapA)
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		server.MountHandlers(api, server.APIDeps{
			Catalog: catalog,
		})
	})

	const (
		readers    = 8
		writers    = 4
		iterations = 40
	)
	errCh := make(chan error, readers+writers)
	var wg sync.WaitGroup

	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				if (id+j)%2 == 0 {
					catalog.Update(snapA)
				} else {
					catalog.Update(snapB)
				}
			}
		}(i)
	}

	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				snap := catalog.Snapshot()
				if len(snap.Agents) != 1 || len(snap.Providers) != 1 || len(snap.Skills) != 1 || len(snap.Forges) != 1 {
					errCh <- fmt.Errorf("inconsistent snapshot: %+v", snap)
					return
				}

				req := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					errCh <- fmt.Errorf("status = %d, want 200", rec.Code)
					return
				}
				var decoded capabilitiesPayload
				if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
					errCh <- fmt.Errorf("decode capabilities: %w", err)
					return
				}
				if len(decoded.Agents) != 1 || len(decoded.Providers) != 1 {
					errCh <- fmt.Errorf("unexpected capabilities lengths: %+v", decoded)
					return
				}
				// Verify no torn read between agents and providers.
				if (decoded.Agents[0].ID == "agent-a" && decoded.Providers[0].ID != "prov-a") ||
					(decoded.Agents[0].ID == "agent-b" && decoded.Providers[0].ID != "prov-b") {
					errCh <- fmt.Errorf("torn capabilities snapshot: agents=%+v providers=%+v", decoded.Agents, decoded.Providers)
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func TestStaticAPIDepsFallbackWithoutLiveCatalog(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		server.MountHandlers(api, server.APIDeps{
			Catalog: nil,
			Agents: []config.AgentSpec{{
				ID:       "static-agent",
				Protocol: config.ProtocolACP,
				Command:  "static-agent",
				Models:   []string{"static-m1"},
			}},
			Providers: []config.ProviderSpec{{
				ID:      "static-provider",
				BaseURL: "http://127.0.0.1:11434/v1",
				Models:  []string{"static-p1"},
			}},
			Skills: []skill.Skill{{Name: "static-skill"}},
			Forges: []discovery.ForgeStatus{{Name: "gh", Path: "/usr/bin/gh", Authenticated: true}},
		})
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	var decoded capabilitiesPayload
	if err := wantJSON(rec, http.StatusOK, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Agents) != 1 || decoded.Agents[0].ID != "static-agent" || !slices.Equal(decoded.Agents[0].Models, []string{"static-m1"}) {
		t.Fatalf("agents = %+v, want static-agent with [static-m1]", decoded.Agents)
	}
	if len(decoded.Providers) != 1 || decoded.Providers[0].ID != "static-provider" || !slices.Equal(decoded.Providers[0].Models, []string{"static-p1"}) {
		t.Fatalf("providers = %+v, want static-provider with [static-p1]", decoded.Providers)
	}
	if len(decoded.Skills) != 1 || decoded.Skills[0].Name != "static-skill" {
		t.Fatalf("skills = %+v, want [static-skill]", decoded.Skills)
	}
	if len(decoded.Forges) != 1 || decoded.Forges[0].Name != "gh" || !decoded.Forges[0].Authenticated {
		t.Fatalf("forges = %+v, want authenticated gh", decoded.Forges)
	}
}
