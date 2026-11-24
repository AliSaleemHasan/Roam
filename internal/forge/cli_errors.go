package forge

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const maxCLIErrorLength = 256

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9_]+|github_pat_[A-Za-z0-9_]+)\b`),
	regexp.MustCompile(`\b(?:glpat|gldt|gloas|glrt)-[A-Za-z0-9_\-]+\b`),
	regexp.MustCompile(`(?i)\b(bearer|token|basic)\s+[A-Za-z0-9._\-+/=]+\b`),
	regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:TOKEN|SECRET|PASSWORD|PASSWD|API_KEY|AUTH)[A-Z0-9_]*)\s*=\s*\S+`),
	regexp.MustCompile(`(?i)\b(token|password|passwd|secret|api[_-]?key|authorization)\s*[:=]\s*\S+`),
	regexp.MustCompile(`://[^/\s:@]+:[^/\s@]+@`),
}

func classifyCLIError(ctx context.Context, bin string, res CommandResult, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("forge: %s command timed out: %w", bin, context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("forge: %s command canceled: %w", bin, context.Canceled)
	}

	raw := strings.TrimSpace(string(res.Stderr))
	if raw == "" && err != nil {
		raw = err.Error()
	}
	sanitized := sanitizeCLIError(raw)
	sentinel := matchCLISentinel(raw)
	if sentinel != nil {
		return fmt.Errorf("%w: %s failed (exit %d): %s", sentinel, bin, res.ExitCode, sanitized)
	}
	return fmt.Errorf("forge: %s failed (exit %d): %s", bin, res.ExitCode, sanitized)
}

func matchCLISentinel(stderr string) error {
	lower := strings.ToLower(stderr)
	switch {
	case strings.Contains(lower, "401") ||
		strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "authentication failed") ||
		strings.Contains(lower, "not logged in"):
		return ErrUnauthorized
	case strings.Contains(lower, "403") || strings.Contains(lower, "forbidden"):
		return ErrForbidden
	case strings.Contains(lower, "404") || strings.Contains(lower, "not found"):
		return ErrNotFound
	case strings.Contains(lower, "429") ||
		strings.Contains(lower, "rate limit") ||
		strings.Contains(lower, "too many requests"):
		return ErrRateLimited
	default:
		return nil
	}
}

func sanitizeCLIError(raw string) string {
	redacted := raw
	for _, pat := range secretPatterns {
		redacted = pat.ReplaceAllStringFunc(redacted, func(match string) string {
			if strings.HasPrefix(match, "://") {
				return "://[REDACTED]@"
			}
			return "[REDACTED]"
		})
	}

	var b strings.Builder
	b.Grow(len(redacted))
	prevSpace := false
	for _, r := range redacted {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}

	clean := strings.TrimSpace(b.String())
	if runes := []rune(clean); len(runes) > maxCLIErrorLength {
		clean = string(runes[:maxCLIErrorLength-3]) + "..."
	}
	if clean == "" {
		return "command failed"
	}
	return clean
}
