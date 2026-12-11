package main_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestMakefileBuildRunner(t *testing.T) {
	text := readRepoFile(t, "Makefile")
	phony, recipes := parseMakefile(string(text))
	if _, ok := recipes["build"]; !ok {
		t.Fatalf("Makefile parser did not see the existing build target")
	}

	var problems []string
	recipe, ok := recipes["build-runner"]
	if !ok {
		problems = append(problems, "build-runner target is missing")
	} else if !recipeBuildsRunner(recipe) {
		problems = append(problems, fmt.Sprintf("build-runner recipe = %q, want CGO_ENABLED=0 $(GO) build -o bin/roam-runner ./cmd/roam-runner", strings.Join(recipe, " ")))
	}
	if !makeWord(phony, "build-runner") {
		problems = append(problems, ".PHONY is missing build-runner")
	}
	if len(problems) > 0 {
		t.Fatalf("Makefile:\n%s", strings.Join(problems, "\n"))
	}
}

func TestGoreleaserRoamRunner(t *testing.T) {
	doc := readYAMLFile(t, ".goreleaser.yaml")
	builds := yamlMaps(t, doc, "builds")
	archives := yamlMaps(t, doc, "archives")

	var problems []string
	roam := findMapID(builds, "roam")
	if roam == nil {
		problems = append(problems, "roam build id is missing")
	}
	runner := findMapID(builds, "roam-runner")
	if runner == nil {
		problems = append(problems, "roam-runner build id is missing")
	} else {
		problems = append(problems, roamRunnerBuildProblems(roam, runner)...)
	}
	if findMapID(archives, "roam") == nil {
		problems = append(problems, "roam archive id is missing")
	}
	archive := findMapID(archives, "roam-runner")
	if archive == nil {
		problems = append(problems, "roam-runner archive id is missing")
	} else if problem := archivePublishesOnly(archive, "roam-runner"); problem != "" {
		problems = append(problems, problem)
	}
	if len(problems) > 0 {
		t.Fatalf(".goreleaser.yaml:\n%s", strings.Join(problems, "\n"))
	}
}

func TestGoreleaserRoamBuild(t *testing.T) {
	doc := readYAMLFile(t, ".goreleaser.yaml")
	builds := yamlMaps(t, doc, "builds")
	roam := findMapID(builds, "roam")
	if roam == nil {
		t.Fatal("roam build id is missing")
	}
	if got, ok := yamlString(roam, "main"); !ok || got != "./cmd/roam" {
		t.Fatalf("roam main = %q, want ./cmd/roam", got)
	}
	if got, ok := yamlString(roam, "binary"); !ok || got != "roam" {
		t.Fatalf("roam binary = %q, want roam", got)
	}
}

func roamRunnerBuildProblems(roam, runner map[string]any) []string {
	var problems []string
	if got, ok := yamlString(runner, "main"); !ok || got != "./cmd/roam-runner" {
		problems = append(problems, fmt.Sprintf("roam-runner main = %q, want ./cmd/roam-runner", got))
	}
	if got, ok := yamlString(runner, "binary"); !ok || got != "roam-runner" {
		problems = append(problems, fmt.Sprintf("roam-runner binary = %q, want roam-runner", got))
	}
	if !buildDisablesCGO(runner) {
		problems = append(problems, "roam-runner build env is missing CGO_ENABLED=0")
	}
	if roam != nil {
		if ok, why := samePlatformMatrix(roam, runner); !ok {
			problems = append(problems, why)
		}
	}
	return problems
}

func recipeBuildsRunner(lines []string) bool {
	fields := strings.Fields(strings.Join(lines, " "))
	has := func(want string) bool {
		for _, field := range fields {
			if field == want {
				return true
			}
		}
		return false
	}
	if !has("CGO_ENABLED=0") || !has("$(GO)") || !has("build") || !has("./cmd/roam-runner") {
		return false
	}
	for i, field := range fields {
		if field == "-o" && i+1 < len(fields) && fields[i+1] == "bin/roam-runner" {
			return true
		}
		if field == "-o=bin/roam-runner" {
			return true
		}
	}
	return false
}

func archivePublishesOnly(archive map[string]any, buildID string) string {
	ids, explicit := archiveBuildIDs(archive)
	if !explicit {
		return "roam-runner archive must set ids or builds to [roam-runner] so it publishes that binary alone"
	}
	if len(ids) != 1 || ids[0] != buildID {
		return fmt.Sprintf("roam-runner archive selects %v, want [%s]", ids, buildID)
	}
	return ""
}

func archiveBuildIDs(archive map[string]any) ([]string, bool) {
	if ids, ok := stringList(archive["ids"]); ok {
		return ids, true
	}
	if ids, ok := stringList(archive["builds"]); ok {
		return ids, true
	}
	return nil, false
}

func buildDisablesCGO(build map[string]any) bool {
	envs, ok := stringList(build["env"])
	if !ok {
		return false
	}
	for _, env := range envs {
		if strings.TrimSpace(env) == "CGO_ENABLED=0" {
			return true
		}
	}
	return false
}

func samePlatformMatrix(roam, runner map[string]any) (bool, string) {
	roamOS, roamArch, roamIgnore := platformMatrix(roam)
	runnerOS, runnerArch, runnerIgnore := platformMatrix(runner)
	if len(roamOS) == 0 || len(roamArch) == 0 {
		return false, "roam build OS/arch matrix is empty"
	}
	if !equalStrings(roamOS, runnerOS) || !equalStrings(roamArch, runnerArch) || !equalStrings(roamIgnore, runnerIgnore) {
		return false, fmt.Sprintf("OS/arch matrix differs: roam goos=%v goarch=%v ignore=%v; roam-runner goos=%v goarch=%v ignore=%v", roamOS, roamArch, roamIgnore, runnerOS, runnerArch, runnerIgnore)
	}
	return true, ""
}

func platformMatrix(build map[string]any) (goos, goarch, ignore []string) {
	goos, _ = stringList(build["goos"])
	goarch, _ = stringList(build["goarch"])
	items, _ := anyList(build["ignore"])
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		ignore = append(ignore, fmt.Sprintf("%v/%v", entry["goos"], entry["goarch"]))
	}
	sort.Strings(goos)
	sort.Strings(goarch)
	sort.Strings(ignore)
	return goos, goarch, ignore
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func findMapID(items []map[string]any, id string) map[string]any {
	for _, item := range items {
		if got, ok := yamlString(item, "id"); ok && got == id {
			return item
		}
	}
	return nil
}

func yamlMaps(t *testing.T, doc map[string]any, key string) []map[string]any {
	t.Helper()
	raw, ok := doc[key]
	if !ok {
		t.Fatalf(".goreleaser.yaml has no %s", key)
	}
	items, ok := anyList(raw)
	if !ok {
		t.Fatalf(".goreleaser.yaml %s = %T, want a list", key, raw)
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			t.Fatalf(".goreleaser.yaml %s entry = %T, want a mapping", key, item)
		}
		out = append(out, entry)
	}
	return out
}

func yamlString(entry map[string]any, key string) (string, bool) {
	value, ok := entry[key]
	if !ok || value == nil {
		return "", false
	}
	text, ok := value.(string)
	return text, ok
}

func stringList(value any) ([]string, bool) {
	switch typed := value.(type) {
	case nil:
		return nil, false
	case string:
		return []string{typed}, true
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, text)
		}
		return out, true
	default:
		return nil, false
	}
}

func anyList(value any) ([]any, bool) {
	items, ok := value.([]any)
	return items, ok
}

func readYAMLFile(t *testing.T, rel string) map[string]any {
	t.Helper()
	raw := readRepoFile(t, rel)
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	if len(doc) == 0 {
		t.Fatalf("%s is not a YAML mapping", rel)
	}
	return doc
}

func readRepoFile(t *testing.T, rel string) []byte {
	t.Helper()
	path := filepath.Join(repoRoot(t), filepath.FromSlash(rel))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return raw
}

func parseMakefile(text string) ([]string, map[string][]string) {
	phony := []string{}
	recipes := map[string][]string{}
	var current []string
	for _, line := range makefileLines(text) {
		if strings.HasPrefix(line, "\t") {
			cmd := strings.TrimSpace(stripMakeComment(strings.TrimPrefix(line, "\t")))
			if cmd == "" || len(current) == 0 {
				continue
			}
			for _, name := range current {
				recipes[name] = append(recipes[name], cmd)
			}
			continue
		}
		current = nil
		names, prereqs, ok := parseMakeRule(line)
		if !ok {
			continue
		}
		if len(names) == 1 && names[0] == ".PHONY" {
			phony = append(phony, prereqs...)
			continue
		}
		for _, name := range names {
			if _, exists := recipes[name]; !exists {
				recipes[name] = nil
			}
		}
		current = names
	}
	return phony, recipes
}

func parseMakeRule(line string) ([]string, []string, bool) {
	code := strings.TrimSpace(stripMakeComment(line))
	if code == "" || strings.HasPrefix(code, "\t") {
		return nil, nil, false
	}
	colon := strings.Index(code, ":")
	if colon <= 0 {
		return nil, nil, false
	}
	right := code[colon+1:]
	if strings.HasPrefix(right, "=") || strings.HasPrefix(strings.TrimLeft(right, " \t"), "=") {
		return nil, nil, false
	}
	if strings.HasPrefix(right, ":") {
		right = right[1:]
		if strings.HasPrefix(right, "=") || strings.HasPrefix(strings.TrimLeft(right, " \t"), "=") {
			return nil, nil, false
		}
	}
	names := strings.Fields(strings.TrimSpace(strings.TrimSuffix(code[:colon], ":")))
	if len(names) == 0 {
		return nil, nil, false
	}
	return names, strings.Fields(strings.TrimSpace(right)), true
}

func makefileLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var lines []string
	var pending string
	continued := false
	for _, line := range strings.Split(text, "\n") {
		if continued {
			pending += " " + line
		} else {
			pending = line
		}
		if strings.HasSuffix(strings.TrimRight(line, " \t"), "\\") {
			pending = strings.TrimRight(pending, " \t")
			pending = strings.TrimSuffix(pending, "\\")
			continued = true
			continue
		}
		lines = append(lines, pending)
		continued = false
	}
	if continued {
		lines = append(lines, pending)
	}
	return lines
}

func stripMakeComment(line string) string {
	if i := strings.Index(line, "#"); i >= 0 {
		return line[:i]
	}
	return line
}

func makeWord(words []string, want string) bool {
	for _, word := range words {
		if word == want {
			return true
		}
	}
	return false
}
