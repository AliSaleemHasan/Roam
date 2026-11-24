package forge

import (
	"fmt"
	"net/url"
	"strings"
)

func ParseRemoteURL(rawURL string) (RemoteInfo, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return RemoteInfo{}, ErrInvalidRemoteURL
	}

	host, rawPath, err := splitRemoteHostAndPath(trimmed)
	if err != nil {
		return RemoteInfo{}, err
	}

	owner, repo, err := splitOwnerAndRepo(rawPath)
	if err != nil {
		return RemoteInfo{}, err
	}

	return RemoteInfo{
		ForgeType: inferForgeType(host),
		Host:      host,
		Owner:     owner,
		Repo:      repo,
	}, nil
}

func splitRemoteHostAndPath(raw string) (string, string, error) {
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return "", "", fmt.Errorf("%w: %v", ErrInvalidRemoteURL, err)
		}
		switch strings.ToLower(parsed.Scheme) {
		case "http", "https", "ssh", "git":
		default:
			return "", "", fmt.Errorf("%w: unsupported scheme %q", ErrInvalidRemoteURL, parsed.Scheme)
		}
		host := strings.ToLower(parsed.Hostname())
		if host == "" {
			return "", "", ErrInvalidRemoteURL
		}
		return host, parsed.Path, nil
	}

	colonIdx := strings.IndexByte(raw, ':')
	if colonIdx <= 0 {
		return "", "", ErrInvalidRemoteURL
	}
	hostPart := raw[:colonIdx]
	if strings.Contains(hostPart, "/") {
		return "", "", ErrInvalidRemoteURL
	}
	if atIdx := strings.LastIndexByte(hostPart, '@'); atIdx >= 0 {
		hostPart = hostPart[atIdx+1:]
	}
	host := strings.ToLower(strings.TrimSpace(hostPart))
	if host == "" || strings.ContainsAny(host, " \t") {
		return "", "", ErrInvalidRemoteURL
	}
	return host, raw[colonIdx+1:], nil
}

func splitOwnerAndRepo(rawPath string) (string, string, error) {
	cleaned := strings.Trim(rawPath, "/")
	cleaned = strings.TrimSuffix(cleaned, ".git")
	cleaned = strings.Trim(cleaned, "/")
	if cleaned == "" {
		return "", "", ErrInvalidRemoteURL
	}

	parts := strings.Split(cleaned, "/")
	if len(parts) < 2 {
		return "", "", ErrInvalidRemoteURL
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", "", ErrInvalidRemoteURL
		}
	}

	repo := parts[len(parts)-1]
	owner := strings.Join(parts[:len(parts)-1], "/")
	return owner, repo, nil
}

func inferForgeType(host string) ForgeType {
	switch {
	case host == "github.com" || strings.HasSuffix(host, ".github.com") || strings.Contains(host, "github"):
		return ForgeGitHub
	case host == "gitlab.com" || strings.HasSuffix(host, ".gitlab.com") || strings.Contains(host, "gitlab"):
		return ForgeGitLab
	case host == "bitbucket.org" || strings.HasSuffix(host, ".bitbucket.org") || strings.Contains(host, "bitbucket"):
		return ForgeBitbucket
	case host == "codeberg.org" || strings.Contains(host, "forgejo"):
		return ForgeForgejo
	case strings.Contains(host, "gitea"):
		return ForgeGitea
	default:
		return ForgeGitea
	}
}
