package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/go-chi/chi/v5"
)

var (
	ErrProviderUnreachable = errors.New("provider unreachable")

	providerIDPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	providerEnvPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	inlineSecretPrefixes = []string{
		"sk-",
		"pk-",
		"rk-",
		"ghp_",
		"gho_",
		"ghu_",
		"ghs_",
		"ghr_",
		"github_pat_",
		"glpat-",
		"xoxb-",
		"xoxp-",
		"xoxa-",
		"xoxr-",
		"aiza",
		"akia",
		"asia",
		"bearer ",
		"-----begin ",
	}
)

type ConnectProviderRequest struct {
	ID            string `json:"id"`
	BaseURL       string `json:"base_url"`
	APIKeyEnv     string `json:"api_key_env,omitempty"`
	SupportsAudio bool   `json:"supports_audio,omitempty"`
}

type RescanFunc func(ctx context.Context) error

type ConnectProviderFunc func(ctx context.Context, req ConnectProviderRequest) (config.ProviderSpec, error)

type connectProviderResponse struct {
	Provider     capabilityProvider   `json:"provider"`
	Capabilities capabilitiesResponse `json:"capabilities"`
}

func mountProviderHandlers(r chi.Router, h *apiHandlers) {
	r.Post("/capabilities/rescan", h.rescanCapabilities)
	r.Post("/providers", h.connectProvider)
}

func (h *apiHandlers) rescanCapabilities(w http.ResponseWriter, r *http.Request) {
	if h.deps.Rescan == nil {
		writeAPIError(w, r, errors.New("server: rescan is not configured"))
		return
	}
	if err := h.deps.Rescan(r.Context()); err != nil {
		writeAPIError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.capabilitiesResponse())
}

func (h *apiHandlers) connectProvider(w http.ResponseWriter, r *http.Request) {
	if h.deps.ConnectProvider == nil {
		writeAPIError(w, r, errors.New("server: provider connection is not configured"))
		return
	}
	var req ConnectProviderRequest
	if err := decodeJSON(r, &req); err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			writeAPIError(w, r, err)
			return
		}
		writeValidationError(w, r, "request body must be valid JSON")
		return
	}

	req.ID = strings.TrimSpace(req.ID)
	req.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	req.APIKeyEnv = strings.TrimSpace(req.APIKeyEnv)

	if detail := validateConnectProviderRequest(req); detail != "" {
		writeValidationError(w, r, detail)
		return
	}

	spec, err := h.deps.ConnectProvider(r.Context(), req)
	if err != nil {
		if errors.Is(err, ErrProviderUnreachable) {
			detail := strings.TrimSpace(strings.TrimPrefix(err.Error(), ErrProviderUnreachable.Error()+":"))
			if detail == "" {
				detail = "could not reach the provider or load its models"
			}
			WriteProblem(
				w,
				http.StatusBadGateway,
				"PROVIDER_UNREACHABLE",
				http.StatusText(http.StatusBadGateway),
				detail,
				requestIDFromRequest(r),
			)
			return
		}
		writeAPIError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, connectProviderResponse{
		Provider: capabilityProvider{
			ID:      spec.ID,
			BaseURL: spec.BaseURL,
			Models:  append([]string(nil), spec.Models...),
		},
		Capabilities: h.capabilitiesResponse(),
	})
}

func validateConnectProviderRequest(req ConnectProviderRequest) string {
	if req.ID == "" {
		return "id is required"
	}
	if !providerIDPattern.MatchString(req.ID) {
		return "id must start with a letter or digit and contain only letters, digits, '.', '_', or '-'"
	}
	if req.BaseURL == "" {
		return "base_url is required"
	}
	u, err := url.Parse(req.BaseURL)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "base_url must be a valid http or https URL"
	}
	if u.User != nil {
		return "base_url must not include userinfo credentials"
	}
	if req.APIKeyEnv != "" {
		if !providerEnvPattern.MatchString(req.APIKeyEnv) || looksLikeProviderInlineSecret(req.APIKeyEnv) {
			return "api_key_env must be an environment variable name, not an inline secret or assignment"
		}
	}
	return ""
}

func looksLikeProviderInlineSecret(val string) bool {
	lower := strings.ToLower(strings.TrimSpace(val))
	for _, prefix := range inlineSecretPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func writeValidationError(w http.ResponseWriter, r *http.Request, detail string) {
	WriteProblem(
		w,
		http.StatusBadRequest,
		"VALIDATION_ERROR",
		http.StatusText(http.StatusBadRequest),
		detail,
		requestIDFromRequest(r),
	)
}
