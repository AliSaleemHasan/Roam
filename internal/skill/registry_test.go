package skill_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/skill"
)

func writeFixture(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
	return path
}

func TestSkillRegistryDiscoversGlobalAndProjectSkillsAndCommands(t *testing.T) {
	globalDir := t.TempDir()
	projectA := t.TempDir()
	projectB := t.TempDir()

	globalDeployPath := writeFixture(t, filepath.Join(globalDir, "deploy", "SKILL.md"), `---
name: deploy
description: Global deployment workflow
---
# Deploy
`)
	projectALintPath := writeFixture(t, filepath.Join(projectA, ".agents", "skills", "lint", "SKILL.md"), `---
name: lint
description: Run project linters
---
# Lint
`)
	projectAReleasePath := writeFixture(t, filepath.Join(projectA, ".claude", "commands", "release.md"), `---
name: release
description: Cut a tagged release
---
# Release
`)
	projectBDeployPath := writeFixture(t, filepath.Join(projectB, ".agents", "skills", "deploy", "SKILL.md"), `---
name: deploy
description: Project B custom deploy
---
# Project B Deploy
`)
	// Non-markdown files in command directories must be ignored.
	writeFixture(t, filepath.Join(projectA, ".claude", "commands", "notes.txt"), "not a command")

	reg := skill.NewSkillRegistry(skill.Options{
		GlobalDir: globalDir,
	})

	got, err := reg.Scan(context.Background(), []string{projectA, projectB})
	if err != nil {
		t.Fatalf("Scan() unexpected error: %v", err)
	}

	type skillKey struct {
		scope      skill.Scope
		projectDir string
		name       string
	}
	byKey := make(map[skillKey]skill.Skill, len(got))
	for _, s := range got {
		key := skillKey{scope: s.Scope, projectDir: s.ProjectDir, name: s.Name}
		if _, dup := byKey[key]; dup {
			t.Fatalf("duplicate skill entry for %+v in %+v", key, got)
		}
		byKey[key] = s
	}

	want := []skill.Skill{
		{
			Name:        "deploy",
			Description: "Global deployment workflow",
			Path:        globalDeployPath,
			Scope:       skill.ScopeGlobal,
			ProjectDir:  "",
		},
		{
			Name:        "lint",
			Description: "Run project linters",
			Path:        projectALintPath,
			Scope:       skill.ScopeProject,
			ProjectDir:  projectA,
		},
		{
			Name:        "release",
			Description: "Cut a tagged release",
			Path:        projectAReleasePath,
			Scope:       skill.ScopeProject,
			ProjectDir:  projectA,
		},
		{
			Name:        "deploy",
			Description: "Project B custom deploy",
			Path:        projectBDeployPath,
			Scope:       skill.ScopeProject,
			ProjectDir:  projectB,
		},
	}

	if len(got) != len(want) {
		t.Fatalf("Scan() returned %d skills, want %d: %+v", len(got), len(want), got)
	}

	for _, expected := range want {
		key := skillKey{scope: expected.Scope, projectDir: expected.ProjectDir, name: expected.Name}
		actual, ok := byKey[key]
		if !ok {
			t.Errorf("missing expected skill %+v in %+v", expected, got)
			continue
		}
		if actual.Description != expected.Description {
			t.Errorf("skill %q (%s) description = %q, want %q", expected.Name, expected.Scope, actual.Description, expected.Description)
		}
		if filepath.Clean(actual.Path) != filepath.Clean(expected.Path) {
			t.Errorf("skill %q (%s) path = %q, want %q", expected.Name, expected.Scope, actual.Path, expected.Path)
		}
	}
}

func TestSkillRegistryHandlesMalformedAndMissingFilesCleanly(t *testing.T) {
	globalDir := t.TempDir()
	projectDir := t.TempDir()
	missingProject := filepath.Join(t.TempDir(), "does-not-exist")

	writeFixture(t, filepath.Join(globalDir, "healthy", "SKILL.md"), `---
name: healthy
description: Valid global skill
---
# Healthy
`)
	writeFixture(t, filepath.Join(projectDir, ".agents", "skills", "broken", "SKILL.md"), `---
name: [unclosed
description: broken yaml
---
# Broken
`)

	reg := skill.NewSkillRegistry(skill.Options{
		GlobalDir: globalDir,
	})

	got, err := reg.Scan(context.Background(), []string{projectDir, missingProject})
	if err != nil {
		t.Fatalf("Scan() unexpected error with malformed/missing inputs: %v", err)
	}

	var foundHealthy bool
	for _, s := range got {
		if s.Name == "healthy" && s.Description == "Valid global skill" && s.Scope == skill.ScopeGlobal {
			foundHealthy = true
		}
		if filepath.Base(filepath.Dir(s.Path)) == "broken" {
			t.Errorf("malformed SKILL.md should be skipped cleanly, got %+v", s)
		}
	}
	if !foundHealthy {
		t.Fatalf("expected healthy skill to be discovered despite malformed sibling, got %+v", got)
	}
}
