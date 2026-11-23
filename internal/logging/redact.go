package logging

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
)

const redactedPlaceholder = "[REDACTED]"

var (
	tokenPrefixPattern = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9._-]+|ghp_[A-Za-z0-9._-]+|glpat-[A-Za-z0-9._-]+)`)
	bearerTokenPattern = regexp.MustCompile(`\bBearer\s+[A-Za-z0-9._~+/=-]+`)
)

type scrubber struct {
	replacer *strings.Replacer
}

func newScrubber(secrets []string) *scrubber {
	seen := make(map[string]struct{}, len(secrets))
	filtered := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		filtered = append(filtered, s)
	}
	if len(filtered) == 0 {
		return &scrubber{}
	}

	sort.Slice(filtered, func(i, j int) bool {
		return len(filtered[i]) > len(filtered[j])
	})

	pairs := make([]string, 0, len(filtered)*2)
	for _, s := range filtered {
		pairs = append(pairs, s, redactedPlaceholder)
	}
	return &scrubber{replacer: strings.NewReplacer(pairs...)}
}

func (s *scrubber) scrub(in string) string {
	if in == "" {
		return in
	}
	out := in
	if s.replacer != nil {
		out = s.replacer.Replace(out)
	}
	out = bearerTokenPattern.ReplaceAllString(out, "Bearer "+redactedPlaceholder)
	out = tokenPrefixPattern.ReplaceAllString(out, redactedPlaceholder)
	return out
}

func (s *scrubber) scrubAttr(a slog.Attr) slog.Attr {
	return slog.Attr{
		Key:   a.Key,
		Value: s.scrubValue(a.Value),
	}
}

func (s *scrubber) scrubValue(v slog.Value) slog.Value {
	v = v.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.StringValue(s.scrub(v.String()))
	case slog.KindGroup:
		attrs := v.Group()
		cleaned := make([]slog.Attr, len(attrs))
		for i, a := range attrs {
			cleaned[i] = s.scrubAttr(a)
		}
		return slog.GroupValue(cleaned...)
	case slog.KindAny:
		val := v.Any()
		if val == nil {
			return v
		}
		if err, ok := val.(error); ok {
			return slog.StringValue(s.scrub(err.Error()))
		}
		if str, ok := val.(fmt.Stringer); ok {
			return slog.StringValue(s.scrub(str.String()))
		}
		if b, err := json.Marshal(val); err == nil {
			rawJSON := string(b)
			if scrubbed := s.scrub(rawJSON); scrubbed != rawJSON {
				return slog.StringValue(scrubbed)
			}
		}
		raw := fmt.Sprint(val)
		if scrubbed := s.scrub(raw); scrubbed != raw {
			return slog.StringValue(scrubbed)
		}
		return v
	default:
		return v
	}
}

type redactingHandler struct {
	inner    slog.Handler
	scrubber *scrubber
}

func NewRedactingHandler(inner slog.Handler, secrets []string) slog.Handler {
	if inner == nil {
		inner = slog.DiscardHandler
	}
	return &redactingHandler{
		inner:    inner,
		scrubber: newScrubber(secrets),
	}
}

func (h *redactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *redactingHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, h.scrubber.scrub(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(h.scrubber.scrubAttr(a))
		return true
	})
	return h.inner.Handle(ctx, clean)
}

func (h *redactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	cleaned := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		cleaned[i] = h.scrubber.scrubAttr(a)
	}
	return &redactingHandler{
		inner:    h.inner.WithAttrs(cleaned),
		scrubber: h.scrubber,
	}
}

func (h *redactingHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &redactingHandler{
		inner:    h.inner.WithGroup(name),
		scrubber: h.scrubber,
	}
}
