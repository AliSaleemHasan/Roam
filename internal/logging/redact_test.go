package logging_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/logging"
)

func parseJSONLines(t *testing.T, raw string) []map[string]any {
	t.Helper()
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	lines := strings.Split(trimmed, "\n")
	records := make([]map[string]any, 0, len(lines))
	for i, line := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("line %d is not valid JSON: %v\nline: %s", i, err, line)
		}
		records = append(records, rec)
	}
	return records
}

func TestLoggerRedactsRegisteredSecretsAcrossMessageAndNestedAttrs(t *testing.T) {
	var buf bytes.Buffer
	secretA := "super-secret-value-98765"
	secretB := "another-private-credential"

	logger := logging.NewLogger(&buf, slog.LevelDebug, []string{"", secretA, secretB})

	logger.WithGroup("req").With(
		slog.String("with_secret", "token="+secretA),
	).Info(
		"connecting with "+secretA,
		slog.String("direct", secretB),
		slog.Any("err", errors.New("failed using "+secretA)),
		slog.Group("auth",
			slog.String("header", "value "+secretB+" end"),
			slog.Group("deep",
				slog.String("nested", secretA),
			),
		),
	)

	raw := buf.String()
	records := parseJSONLines(t, raw)
	if len(records) != 1 {
		t.Fatalf("expected 1 JSON log line, got %d:\n%s", len(records), raw)
	}

	if strings.Contains(raw, secretA) {
		t.Errorf("log output leaked registered secret %q:\n%s", secretA, raw)
	}
	if strings.Contains(raw, secretB) {
		t.Errorf("log output leaked registered secret %q:\n%s", secretB, raw)
	}

	rec := records[0]
	if _, ok := rec["msg"].(string); !ok {
		t.Fatalf("expected string msg field, got %T", rec["msg"])
	}
	req, ok := rec["req"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested req group object, got %T (%v)", rec["req"], rec["req"])
	}
	if _, ok := req["with_secret"].(string); !ok {
		t.Errorf("expected req.with_secret string, got %T", req["with_secret"])
	}
	auth, ok := req["auth"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested req.auth group object, got %T", req["auth"])
	}
	deep, ok := auth["deep"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested req.auth.deep group object, got %T", auth["deep"])
	}
	if _, ok := deep["nested"].(string); !ok {
		t.Errorf("expected req.auth.deep.nested string, got %T", deep["nested"])
	}
}

func TestLoggerRedactsKnownTokenPrefixes(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.NewLogger(&buf, slog.LevelInfo, nil)

	tokens := []struct {
		name    string
		full    string
		payload string
	}{
		{name: "openai", full: "sk-proj-abc123XYZ789secret", payload: "abc123XYZ789secret"},
		{name: "github", full: "ghp_1234567890abcdefABCDEF99", payload: "1234567890abcdefABCDEF99"},
		{name: "gitlab", full: "glpat-abcdef1234567890token", payload: "abcdef1234567890token"},
		{name: "bearer", full: "Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig", payload: "eyJhbGciOiJIUzI1NiJ9"},
	}

	for _, tc := range tokens {
		logger.Info(
			"outbound call with "+tc.full,
			slog.String("header", tc.full),
			slog.Group("nested", slog.String("credential", "auth="+tc.full)),
		)
	}

	raw := buf.String()
	records := parseJSONLines(t, raw)
	if len(records) != len(tokens) {
		t.Fatalf("expected %d JSON log lines, got %d:\n%s", len(tokens), len(records), raw)
	}

	for _, tc := range tokens {
		if strings.Contains(raw, tc.payload) {
			t.Errorf("%s token payload %q leaked in log output:\n%s", tc.name, tc.payload, raw)
		}
	}
}

func TestLoggerPreservesNonSecretValuesAndLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.NewLogger(&buf, slog.LevelInfo, []string{"", "my-secret-token"})

	logger.Debug("debug message should be filtered out", slog.String("ignored", "yes"))
	logger.Info(
		"session started",
		slog.String("project", "roam"),
		slog.Int("port", 443),
		slog.Bool("ok", true),
		slog.Group("meta",
			slog.String("branch", "main"),
			slog.String("url", "https://example.ts.net/api/sessions"),
		),
	)

	raw := buf.String()
	records := parseJSONLines(t, raw)
	if len(records) != 1 {
		t.Fatalf("expected 1 JSON log line (Debug filtered), got %d:\n%s", len(records), raw)
	}

	rec := records[0]
	if got := rec["msg"]; got != "session started" {
		t.Errorf("msg = %v, want %q", got, "session started")
	}
	if got := rec["level"]; got != "INFO" {
		t.Errorf("level = %v, want %q", got, "INFO")
	}
	if got := rec["project"]; got != "roam" {
		t.Errorf("project = %v, want %q", got, "roam")
	}
	if got := rec["port"]; got != float64(443) {
		t.Errorf("port = %v, want 443", got)
	}
	if got := rec["ok"]; got != true {
		t.Errorf("ok = %v, want true", got)
	}
	meta, ok := rec["meta"].(map[string]any)
	if !ok {
		t.Fatalf("expected meta group object, got %T", rec["meta"])
	}
	if got := meta["branch"]; got != "main" {
		t.Errorf("meta.branch = %v, want %q", got, "main")
	}
	if got := meta["url"]; got != "https://example.ts.net/api/sessions" {
		t.Errorf("meta.url = %v, want %q", got, "https://example.ts.net/api/sessions")
	}
}

func TestMakefileDefinesRequiredTargets(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	for _, target := range []string{"build", "test", "test-race", "vet"} {
		cmd := exec.Command("make", "-n", "-C", repoRoot, target)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("make -n %s failed: %v\noutput: %s", target, err, string(out))
		}
	}
}
