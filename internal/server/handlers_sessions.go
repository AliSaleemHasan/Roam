package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/agent"
	"github.com/AliSaleemHasan/roam/internal/session"
	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/go-chi/chi/v5"
)

const inputEventKind = "event.input"

type sessionJSON struct {
	ID              string `json:"id"`
	ProjectID       string `json:"project_id"`
	AgentID         string `json:"agent_id"`
	ModelID         string `json:"model_id"`
	WorktreePath    string `json:"worktree_path,omitempty"`
	Branch          string `json:"branch,omitempty"`
	Status          string `json:"status"`
	NativeSessionID string `json:"native_session_id,omitempty"`
	UpdatedAt       int64  `json:"updated_at,omitempty"`
}

type checkpointJSON struct {
	ID              string `json:"id"`
	SessionID       string `json:"session_id,omitempty"`
	StepIndex       int    `json:"step_index"`
	NativeSessionID string `json:"native_session_id,omitempty"`
	SummaryBrief    string `json:"summary_brief,omitempty"`
	GitHeadSHA      string `json:"git_head_sha,omitempty"`
	FailureReason   string `json:"failure_reason,omitempty"`
	CreatedAt       int64  `json:"created_at,omitempty"`
}

type permissionJSON struct {
	ID       string `json:"id"`
	ToolName string `json:"tool_name,omitempty"`
	Status   string `json:"status"`
}

type createSessionRequest struct {
	ProjectID     string `json:"project_id"`
	AgentID       string `json:"agent_id"`
	ModelID       string `json:"model_id"`
	UseWorktree   *bool  `json:"use_worktree"`
	InitialPrompt string `json:"initial_prompt"`
}

type resumeSessionRequest struct {
	OverridePrompt string `json:"override_prompt"`
}

type handoffSessionRequest struct {
	TargetAgentID string `json:"target_agent_id"`
	TargetModelID string `json:"target_model_id"`
	Note          string `json:"note"`
}

type permissionDecisionRequest struct {
	Decision string `json:"decision"`
}

type textInputRequest struct {
	Text string `json:"text"`
}

type acceptedInput struct {
	Text     string `json:"text,omitempty"`
	Filename string `json:"filename,omitempty"`
	MIME     string `json:"mime,omitempty"`
	Size     int    `json:"size,omitempty"`
}

func mountSessionHandlers(r chi.Router, h *apiHandlers) {
	r.Get("/sessions", h.listSessions)
	r.Post("/sessions", h.createSession)
	r.Get("/sessions/{id}", h.getSession)
	r.Delete("/sessions/{id}", h.deleteSession)
	r.Post("/sessions/{id}/input", h.postSessionInput)
	r.Post("/sessions/{id}/resize", h.postSessionResize)
	r.Post("/sessions/{id}/resume", h.postSessionResume)
	r.Post("/sessions/{id}/handoff", h.postSessionHandoff)
	r.Post("/sessions/{id}/permission/{perm_id}", h.postPermissionReply)
	r.Post("/sessions/{id}/stop", h.postSessionStop)
}

func (h *apiHandlers) listSessions(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: store is not configured"))
		return
	}
	limit, err := parseLimit(r.URL.Query().Get("limit"))
	if err != nil {
		writeBadRequest(w, r, err.Error())
		return
	}
	sessions, next, err := h.deps.Store.ListSessions(r.Context(), store.SessionFilter{
		ProjectID: strings.TrimSpace(r.URL.Query().Get("project_id")),
		Status:    strings.TrimSpace(r.URL.Query().Get("status")),
		Cursor:    r.URL.Query().Get("cursor"),
		Limit:     limit,
	})
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	items := make([]sessionJSON, 0, len(sessions))
	for _, sess := range sessions {
		items = append(items, sessionToJSON(sess))
	}
	writeJSON(w, http.StatusOK, pageJSON[sessionJSON]{
		Items:      items,
		NextCursor: next,
	})
}

func (h *apiHandlers) createSession(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	var req createSessionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	req.AgentID = strings.TrimSpace(req.AgentID)
	req.ModelID = strings.TrimSpace(req.ModelID)
	if req.ProjectID == "" || req.AgentID == "" || req.ModelID == "" {
		writeBadRequest(w, r, "project_id, agent_id, and model_id are required")
		return
	}
	if h.rejectUnprovidedModel(w, r, req.AgentID, req.ModelID) {
		return
	}
	sess, err := h.deps.Engine.Create(r.Context(), session.CreateRequest{
		ProjectID:     req.ProjectID,
		AgentID:       req.AgentID,
		ModelID:       req.ModelID,
		InitialPrompt: req.InitialPrompt,
		UseWorktree:   req.UseWorktree,
	})
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Session sessionJSON `json:"session"`
	}{Session: sessionToJSON(sess)})
}

func (h *apiHandlers) getSession(w http.ResponseWriter, r *http.Request) {
	if h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: store is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	sess, err := h.deps.Store.GetSession(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	var latest *checkpointJSON
	cp, err := h.deps.Store.LatestCheckpoint(r.Context(), id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeAPIError(w, r, err)
		return
	}
	if err == nil {
		encoded := checkpointToJSON(cp)
		latest = &encoded
	}
	prompts, err := h.deps.Store.ListPendingPermissionPrompts(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	pending := make([]permissionJSON, 0, len(prompts))
	for _, prompt := range prompts {
		pending = append(pending, permissionJSON{
			ID:       prompt.ID,
			ToolName: prompt.ToolName,
			Status:   prompt.Status,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Session            sessionJSON      `json:"session"`
		LatestCheckpoint   *checkpointJSON  `json:"latest_checkpoint"`
		PendingPermissions []permissionJSON `json:"pending_permissions"`
	}{
		Session:            sessionToJSON(sess),
		LatestCheckpoint:   latest,
		PendingPermissions: pending,
	})
}

func (h *apiHandlers) postSessionInput(w http.ResponseWriter, r *http.Request) {
	if isMultipartRequest(r) {
		h.postSessionAudioInput(w, r)
		return
	}
	if h.deps.Engine == nil || h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	var req textInputRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	if err := h.deps.Engine.SendInput(r.Context(), id, agent.Input{Text: req.Text}); err != nil {
		writeAPIError(w, r, err)
		return
	}
	ev, err := h.appendInputEvent(r.Context(), id, acceptedInput{Text: req.Text})
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeAcceptedEvent(w, ev.ID)
}

func (h *apiHandlers) postSessionResize(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		Rows uint16 `json:"rows"`
		Cols uint16 `json:"cols"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	if err := h.deps.Engine.Resize(r.Context(), id, req.Rows, req.Cols); err != nil {
		if errors.Is(err, agent.ErrWinsizeOutOfRange) {
			writeBadRequest(w, r, err.Error())
			return
		}
		writeAPIError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandlers) postSessionAudioInput(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil || h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	sess, err := h.deps.Store.GetSession(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	if !sessionAcceptsInput(sess.Status) {
		writeAPIError(w, r, session.ErrInvalidTransition)
		return
	}
	if err := r.ParseMultipartForm(DefaultMaxMultipartBodyBytes); err != nil {
		writeAPIError(w, r, err)
		return
	}
	file, header, err := r.FormFile("audio")
	if err != nil {
		writeBadRequest(w, r, "audio file is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	if len(data) == 0 {
		writeBadRequest(w, r, "audio file is empty")
		return
	}
	mimeType := audioMIME(header)
	if !strings.HasPrefix(mimeType, "audio/") {
		writeBadRequest(w, r, "audio file must have an audio content type")
		return
	}
	if err := h.deps.Engine.SendInput(r.Context(), id, agent.Input{
		Audio: &agent.AudioInput{Data: data, Format: mimeType},
	}); err != nil {
		var agentErr *agent.AgentError
		if errors.As(err, &agentErr) && agentErr != nil && agentErr.Kind == agent.ErrorProtocol && strings.Contains(strings.ToLower(agentErr.Message), "audio") {
			writeBadRequest(w, r, agentErr.Message)
			return
		}
		writeAPIError(w, r, err)
		return
	}
	filename := ""
	if header != nil {
		filename = header.Filename
	}
	ev, err := h.appendInputEvent(r.Context(), id, acceptedInput{
		Filename: filename,
		MIME:     mimeType,
		Size:     len(data),
	})
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeAcceptedEvent(w, ev.ID)
}

func (h *apiHandlers) postSessionResume(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	var req resumeSessionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	checkpointID, err := h.latestCheckpointID(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	sess, err := h.deps.Engine.Resume(r.Context(), id, req.OverridePrompt)
	if err != nil {
		writeResumeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, struct {
		Session                 sessionJSON `json:"session"`
		ResumedFromCheckpointID string      `json:"resumed_from_checkpoint_id"`
	}{
		Session:                 sessionToJSON(sess),
		ResumedFromCheckpointID: checkpointID,
	})
}

func writeResumeError(w http.ResponseWriter, r *http.Request, err error) {
	var agentErr *agent.AgentError
	if errors.As(err, &agentErr) && agentErr != nil && agentErr.Kind == agent.ErrorProcessCrash {
		status, code := classifyAPIError(err)
		WriteProblem(w, status, code, http.StatusText(status), err.Error()+" Check that the agent is installed.", requestIDFromRequest(r))
		return
	}
	writeAPIError(w, r, err)
}

func (h *apiHandlers) postSessionHandoff(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	var req handoffSessionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	req.TargetAgentID = strings.TrimSpace(req.TargetAgentID)
	req.TargetModelID = strings.TrimSpace(req.TargetModelID)
	if req.TargetAgentID == "" || req.TargetModelID == "" {
		writeBadRequest(w, r, "target_agent_id and target_model_id are required")
		return
	}
	if h.rejectUnprovidedModel(w, r, req.TargetAgentID, req.TargetModelID) {
		return
	}
	checkpointID, err := h.latestCheckpointID(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	sess, err := h.deps.Engine.Handoff(r.Context(), id, req.TargetAgentID, req.TargetModelID, req.Note)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, struct {
		Session             sessionJSON `json:"session"`
		HandoffCheckpointID string      `json:"handoff_checkpoint_id"`
	}{
		Session:             sessionToJSON(sess),
		HandoffCheckpointID: checkpointID,
	})
}

func (h *apiHandlers) postPermissionReply(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil || h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	permID := chi.URLParam(r, "perm_id")
	var req permissionDecisionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, r, "request body must be JSON")
		return
	}
	decision := agent.PermissionDecision(strings.TrimSpace(req.Decision))
	if decision != agent.PermissionAllow && decision != agent.PermissionDeny {
		writeBadRequest(w, r, "decision must be allow or deny")
		return
	}
	if err := h.deps.Engine.ResolvePermission(r.Context(), id, permID, decision); err != nil {
		writeAPIError(w, r, err)
		return
	}
	prompt, err := h.deps.Store.GetPermissionPrompt(r.Context(), permID)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		PermissionID string `json:"permission_id"`
		Status       string `json:"status"`
	}{
		PermissionID: prompt.ID,
		Status:       prompt.Status,
	})
}

const couldNotStopDetail = "Could not stop this session."

func (h *apiHandlers) deleteSession(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil || h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	err := h.deps.Engine.Delete(r.Context(), chi.URLParam(r, "id"))
	if errors.Is(err, session.ErrCouldNotStop) {
		writeCouldNotStop(w, r)
		return
	}
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandlers) postSessionStop(w http.ResponseWriter, r *http.Request) {
	if h.deps.Engine == nil || h.deps.Store == nil {
		writeAPIError(w, r, errors.New("server: session engine is not configured"))
		return
	}
	id := chi.URLParam(r, "id")
	stopErr := h.deps.Engine.Stop(r.Context(), id)
	if errors.Is(stopErr, session.ErrSessionNotFound) {
		writeAPIError(w, r, stopErr)
		return
	}
	sess, err := h.deps.Store.GetSession(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	// An engine error after the session is already paused or terminal is still success.
	// A process that did not pause gets one fixed sentence, never the raw Go error.
	if !stopStatusSettled(sess.Status) {
		writeCouldNotStop(w, r)
		return
	}
	checkpointID, err := h.latestCheckpointID(r.Context(), id)
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		SessionID    string `json:"session_id"`
		Status       string `json:"status"`
		CheckpointID string `json:"checkpoint_id"`
	}{
		SessionID:    sess.ID,
		Status:       sess.Status,
		CheckpointID: checkpointID,
	})
}

func stopStatusSettled(status string) bool {
	switch agent.SessionState(status) {
	case agent.StatePausedResumable, agent.StateCompleted, agent.StateFailed:
		return true
	default:
		return false
	}
}

func writeCouldNotStop(w http.ResponseWriter, r *http.Request) {
	WriteProblem(
		w,
		http.StatusInternalServerError,
		"INTERNAL_ERROR",
		http.StatusText(http.StatusInternalServerError),
		couldNotStopDetail,
		requestIDFromRequest(r),
	)
}

func (h *apiHandlers) rejectUnprovidedModel(w http.ResponseWriter, r *http.Request, agentID, modelID string) bool {
	snap := h.catalogSnapshot()
	models, configured := configuredModels(agentID, snap.Agents, snap.Providers)
	if !configured || slices.Contains(models, modelID) {
		return false
	}
	writeBadRequest(w, r, fmt.Sprintf("%s is not one that agent %s provides", modelID, agentID))
	return true
}

func (h *apiHandlers) latestCheckpointID(ctx context.Context, sessionID string) (string, error) {
	if h.deps.Store == nil {
		return "", errors.New("server: store is not configured")
	}
	cp, err := h.deps.Store.LatestCheckpoint(ctx, sessionID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return cp.ID, nil
}

func (h *apiHandlers) appendInputEvent(ctx context.Context, sessionID string, input acceptedInput) (store.Event, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return store.Event{}, err
	}
	var events []store.Event
	write := func() error {
		var err error
		events, err = h.deps.Store.AppendEvents(ctx, []store.Event{{
			SessionID:   sessionID,
			Kind:        inputEventKind,
			PayloadJSON: string(payload),
		}})
		if err != nil {
			return err
		}
		if len(events) != 1 || events[0].ID <= 0 {
			return errors.New("server: accepted input was not stored")
		}
		if h.deps.EventPublisher != nil {
			h.deps.EventPublisher(events[0])
		}
		return nil
	}
	if h.deps.Engine != nil {
		err = h.deps.Engine.WithFlushLock(write)
	} else {
		err = write()
	}
	if err != nil {
		return store.Event{}, err
	}
	return events[0], nil
}

func writeAcceptedEvent(w http.ResponseWriter, eventID int64) {
	writeJSON(w, http.StatusAccepted, struct {
		AcceptedEventID int64 `json:"accepted_event_id"`
	}{AcceptedEventID: eventID})
}

func sessionToJSON(sess store.Session) sessionJSON {
	return sessionJSON{
		ID:              sess.ID,
		ProjectID:       sess.ProjectID,
		AgentID:         sess.AgentID,
		ModelID:         sess.ModelID,
		WorktreePath:    sess.WorktreePath,
		Branch:          sess.Branch,
		Status:          sess.Status,
		NativeSessionID: sess.NativeSessionID,
		UpdatedAt:       sess.UpdatedAt,
	}
}

func checkpointToJSON(cp store.Checkpoint) checkpointJSON {
	return checkpointJSON{
		ID:              cp.ID,
		SessionID:       cp.SessionID,
		StepIndex:       cp.StepIndex,
		NativeSessionID: cp.NativeSessionID,
		SummaryBrief:    cp.SummaryBrief,
		GitHeadSHA:      cp.GitHeadSHA,
		FailureReason:   cp.FailureReason,
		CreatedAt:       cp.CreatedAt,
	}
}

func sessionAcceptsInput(status string) bool {
	switch agent.SessionState(status) {
	case agent.StateRunning, agent.StateWaitingPermission:
		return true
	default:
		return false
	}
}

func audioMIME(header *multipart.FileHeader) string {
	if header == nil {
		return ""
	}
	mimeType := header.Header.Get("Content-Type")
	if parsed, _, err := mime.ParseMediaType(mimeType); err == nil {
		mimeType = parsed
	}
	if mimeType == "" {
		mimeType = mime.TypeByExtension(strings.ToLower(filepath.Ext(header.Filename)))
	}
	return mimeType
}
