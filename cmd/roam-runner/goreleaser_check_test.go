package main_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestGoreleaserCheckTarget(t *testing.T) {
	var problems []string
	problems = append(problems, makefileGoreleaserCheckProblems(string(readRepoFile(t, "Makefile")))...)
	problems = append(problems, ciGoreleaserCheckProblems(t)...)
	release := string(readRepoFile(t, ".github/workflows/release.yml"))
	if !strings.Contains(release, "args: release --clean") {
		problems = append(problems, "release.yml is missing args: release --clean")
	}
	if len(problems) > 0 {
		t.Fatalf("goreleaser check:\n%s", strings.Join(problems, "\n"))
	}
}

func makefileGoreleaserCheckProblems(text string) []string {
	phony, recipes := parseMakefile(text)
	var problems []string
	if !makeWord(phony, "goreleaser-check") {
		problems = append(problems, ".PHONY is missing goreleaser-check")
	}
	recipe, ok := recipes["goreleaser-check"]
	if !ok {
		problems = append(problems, "goreleaser-check target is missing")
		return problems
	}
	if !recipeIsGoreleaserCheck(recipe) {
		problems = append(problems, fmt.Sprintf("goreleaser-check recipe = %q, want a line whose command is goreleaser check", strings.Join(recipe, " ")))
	}
	return problems
}

func recipeIsGoreleaserCheck(lines []string) bool {
	for _, line := range lines {
		if strings.Join(strings.Fields(line), " ") == "goreleaser check" {
			return true
		}
	}
	return false
}

func ciGoreleaserCheckProblems(t *testing.T) []string {
	t.Helper()
	doc := readYAMLFile(t, ".github/workflows/ci.yml")
	var problems []string
	foundAction := false
	foundCheck := false
	for _, step := range workflowSteps(doc) {
		uses, _ := yamlString(step, "uses")
		if !strings.Contains(uses, "goreleaser/goreleaser-action") {
			continue
		}
		foundAction = true
		if !stepArgsAre(step, "check") {
			continue
		}
		foundCheck = true
		if stepSetsGitHubToken(step) {
			problems = append(problems, "ci goreleaser check step sets GITHUB_TOKEN")
		}
	}
	if !foundAction {
		problems = append(problems, "ci.yml does not use goreleaser/goreleaser-action")
	}
	if !foundCheck {
		problems = append(problems, "ci.yml does not set args: check on the goreleaser step")
	}
	return problems
}

func workflowSteps(doc map[string]any) []map[string]any {
	jobs, _ := doc["jobs"].(map[string]any)
	var steps []map[string]any
	for _, jobValue := range jobs {
		job, ok := jobValue.(map[string]any)
		if !ok {
			continue
		}
		raw, ok := anyList(job["steps"])
		if !ok {
			continue
		}
		for _, item := range raw {
			step, ok := item.(map[string]any)
			if !ok {
				continue
			}
			steps = append(steps, step)
		}
	}
	return steps
}

func stepArgsAre(step map[string]any, want string) bool {
	with, _ := step["with"].(map[string]any)
	args, ok := yamlString(with, "args")
	return ok && strings.TrimSpace(args) == want
}

func stepSetsGitHubToken(step map[string]any) bool {
	env, ok := step["env"].(map[string]any)
	if !ok {
		return false
	}
	_, set := env["GITHUB_TOKEN"]
	return set
}
