package transport

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrOwnerMismatch  = errors.New("transport: owner login does not match locked owner")
	ErrSharedIdentity = errors.New("transport: shared Tailscale node cannot be daemon owner")
	ErrTaggedIdentity = errors.New("transport: tagged Tailscale node cannot be daemon owner")
	ErrEmptyOwner     = errors.New("transport: owner login must not be empty")
)

type WhoIsIdentity struct {
	LoginName string
	IsShared  bool
	IsTagged  bool
}

type WhoIsClient interface {
	WhoIs(ctx context.Context, remoteAddr string) (WhoIsIdentity, error)
}

type OwnerStore interface {
	GetOwner(ctx context.Context) (string, error)
	SetOwnerIfEmpty(ctx context.Context, ownerLogin string) (bool, error)
}

type OwnerBootstrapOptions struct {
	OwnerOverride string
	RemoteAddr    string
}

func BootstrapOwner(ctx context.Context, st OwnerStore, whois WhoIsClient, opts OwnerBootstrapOptions) (string, error) {
	if st == nil {
		return "", errors.New("transport: owner store must not be nil")
	}

	candidate, err := resolveOwnerCandidate(ctx, whois, opts)
	if err != nil {
		return "", err
	}

	existing, err := st.GetOwner(ctx)
	if err != nil {
		return "", fmt.Errorf("get locked owner: %w", err)
	}
	if existing != "" {
		if existing != candidate {
			return "", fmt.Errorf("%w: locked to %q, got %q", ErrOwnerMismatch, existing, candidate)
		}
		return existing, nil
	}

	set, err := st.SetOwnerIfEmpty(ctx, candidate)
	if err != nil {
		return "", fmt.Errorf("persist owner: %w", err)
	}
	if !set {
		locked, err := st.GetOwner(ctx)
		if err != nil {
			return "", fmt.Errorf("re-read locked owner: %w", err)
		}
		if locked != candidate {
			return "", fmt.Errorf("%w: locked to %q, got %q", ErrOwnerMismatch, locked, candidate)
		}
		return locked, nil
	}

	return candidate, nil
}

func resolveOwnerCandidate(ctx context.Context, whois WhoIsClient, opts OwnerBootstrapOptions) (string, error) {
	if override := strings.TrimSpace(opts.OwnerOverride); override != "" {
		return override, nil
	}
	if whois == nil {
		return "", errors.New("transport: whois client required when owner override is not set")
	}
	remoteAddr := strings.TrimSpace(opts.RemoteAddr)
	if remoteAddr == "" {
		return "", errors.New("transport: remote address required for whois owner lookup")
	}

	identity, err := whois.WhoIs(ctx, remoteAddr)
	if err != nil {
		return "", fmt.Errorf("whois lookup: %w", err)
	}
	if identity.IsShared {
		return "", ErrSharedIdentity
	}
	if identity.IsTagged {
		return "", ErrTaggedIdentity
	}

	login := strings.TrimSpace(identity.LoginName)
	if login == "" {
		return "", ErrEmptyOwner
	}
	return login, nil
}
