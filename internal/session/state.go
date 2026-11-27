package session

import (
	"encoding/json"

	"github.com/AliSaleemHasan/roam/internal/agent"
)

func targetStateForEvent(ev agent.AgentEvent) (agent.SessionState, bool) {
	switch ev.Type {
	case agent.EventPermission:
		return agent.StateWaitingPermission, true
	case agent.EventError:
		if ev.Error != nil && isRecoverableFailure(ev.Error.Kind) {
			return agent.StatePausedResumable, true
		}
		return agent.StateFailed, true
	case agent.EventStatus:
		if ev.Status != nil && ev.Status.State != "" {
			return ev.Status.State, true
		}
	}
	return "", false
}

func canTransition(from, to agent.SessionState) bool {
	if from == to {
		return true
	}
	switch from {
	case agent.StateRunning:
		switch to {
		case agent.StateWaitingPermission, agent.StatePausedResumable, agent.StateCompleted, agent.StateFailed:
			return true
		}
	case agent.StateWaitingPermission:
		switch to {
		case agent.StateRunning, agent.StatePausedResumable, agent.StateCompleted, agent.StateFailed:
			return true
		}
	case agent.StatePausedResumable:
		switch to {
		case agent.StateRunning, agent.StateFailed:
			return true
		}
	case agent.StateCompleted, agent.StateFailed:
		return false
	}
	return false
}

func isTerminal(state agent.SessionState) bool {
	return state == agent.StateCompleted || state == agent.StateFailed
}

func encodeEventPayload(ev agent.AgentEvent) string {
	var raw any
	switch ev.Type {
	case agent.EventChunk:
		if ev.Chunk != nil {
			raw = ev.Chunk
		}
	case agent.EventBlock:
		if ev.Block != nil {
			raw = ev.Block
		}
	case agent.EventPermission:
		if ev.Permission != nil {
			raw = ev.Permission
		}
	case agent.EventStatus:
		if ev.Status != nil {
			raw = ev.Status
		}
	case agent.EventError:
		if ev.Error != nil {
			raw = struct {
				Kind    agent.ErrorKind `json:"kind"`
				Message string          `json:"message,omitempty"`
				Error   string          `json:"error,omitempty"`
			}{
				Kind:    ev.Error.Kind,
				Message: ev.Error.Message,
				Error:   ev.Error.Error(),
			}
		}
	default:
		raw = ev
	}
	if raw == nil {
		return "{}"
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return "{}"
	}
	return string(b)
}
