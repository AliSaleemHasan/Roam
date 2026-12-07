package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/store"
	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func TestProjectDiffFailureUsesOneSentence(t *testing.T) {
	h := newHandlerHarness(t, vcs.NewGitDriver())
	const projectID = "proj-diff-sentence"
	mustSeedProject(t, h.fx.store, store.Project{
		ID:        projectID,
		Name:      "Plain notes",
		Path:      mkdirUnder(t, h.root, "plain-notes"),
		VCSType:   "none",
		UpdatedAt: 21,
	})

	const want = "Could not read the project diff."
	checks := []struct {
		name string
		rec  *httptest.ResponseRecorder
	}{
		{
			name: "stat",
			rec:  h.request(http.MethodGet, "/api/v1/projects/"+projectID+"/diff?stat=1", nil, ""),
		},
		{
			name: "file",
			rec:  h.request(http.MethodGet, "/api/v1/projects/"+projectID+"/diff?file=README.md", nil, ""),
		},
	}

	var failed []string
	for _, check := range checks {
		detail, err := diffProblemDetail(check.rec.Body.Bytes())
		body := check.rec.Body.String()
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v (status %d body %s)", check.name, err, check.rec.Code, body))
			continue
		}
		if detail != want {
			failed = append(failed, fmt.Sprintf("%s detail = %q, want %q (status %d)", check.name, clipDiffDetail(detail), want, check.rec.Code))
			continue
		}
		if diffBodyLeakedGit(body) {
			failed = append(failed, fmt.Sprintf("%s body leaked git stderr: %s", check.name, body))
		}
	}
	if len(failed) > 0 {
		t.Fatalf("diff failure sentence:\n%s", strings.Join(failed, "\n"))
	}
}

func diffProblemDetail(raw []byte) (string, error) {
	var body struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return "", fmt.Errorf("json: %w", err)
	}
	return body.Detail, nil
}

func diffBodyLeakedGit(body string) bool {
	return strings.Contains(body, "not a git repository") ||
		strings.Contains(body, "Not a git repository") ||
		strings.Contains(body, "fatal:") ||
		strings.Contains(body, "command failed")
}

func clipDiffDetail(detail string) string {
	flat := strings.Join(strings.Fields(detail), " ")
	const limit = 160
	if len(flat) <= limit {
		return flat
	}
	return flat[:limit] + "..."
}
