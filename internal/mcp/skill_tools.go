package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/config"
	"github.com/AliSaleemHasan/roam/internal/skill"
)

const maxSkillReadBytes = 256 * 1024

func RegisterSkillTools(reg *ToolRegistry, cfg SkillToolsConfig) error {
	if reg == nil {
		return errors.New("mcp: nil tool registry")
	}
	if cfg.Registry == nil {
		return errors.New("mcp: skill registry must not be nil")
	}

	skillReg := cfg.Registry
	projectDirs := make([]string, len(cfg.ProjectDirs))
	copy(projectDirs, cfg.ProjectDirs)
	timeout := cfg.Timeout

	defs := []ToolDefinition{
		{
			Name:        "skill.list",
			Description: "List discovered global and project skills available to the session.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, _ json.RawMessage) (any, error) {
				skills, err := skillReg.Scan(ctx, projectDirs)
				if err != nil {
					return nil, err
				}
				if skills == nil {
					skills = []skill.Skill{}
				}
				return skills, nil
			},
		},
		{
			Name:        "skill.read",
			Description: "Read the full markdown content of a discovered skill by name.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string","description":"Skill name returned by skill.list"},"scope":{"type":"string","enum":["global","project"],"description":"Optional scope filter"},"project_dir":{"type":"string","description":"Optional project directory filter for project-scoped skills"}},"required":["name"]}`),
			Timeout:     timeout,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				var in struct {
					Name       string      `json:"name"`
					Scope      skill.Scope `json:"scope"`
					ProjectDir string      `json:"project_dir"`
				}
				if err := decodeToolArgs(args, &in); err != nil {
					return nil, err
				}
				name := strings.TrimSpace(in.Name)
				if name == "" {
					return nil, fmt.Errorf("%w: name must not be empty", ErrInvalidArguments)
				}
				if in.Scope != "" && in.Scope != skill.ScopeGlobal && in.Scope != skill.ScopeProject {
					return nil, fmt.Errorf("%w: scope must be global or project", ErrInvalidArguments)
				}

				skills, err := skillReg.Scan(ctx, projectDirs)
				if err != nil {
					return nil, err
				}

				matched, ok := selectSkill(skills, name, in.Scope, in.ProjectDir)
				if !ok {
					return nil, &ToolError{
						Code:    "skill_not_found",
						Message: fmt.Sprintf("skill %q not found", name),
						Err:     ErrSkillNotFound,
					}
				}

				content, err := readValidatedSkillFile(skillReg, matched)
				if err != nil {
					return nil, err
				}

				return SkillReadOutput{
					Name:        matched.Name,
					Description: matched.Description,
					Path:        matched.Path,
					Scope:       matched.Scope,
					ProjectDir:  matched.ProjectDir,
					Content:     content,
				}, nil
			},
		},
	}

	for _, def := range defs {
		if err := reg.Register(def); err != nil {
			return err
		}
	}
	return nil
}

func selectSkill(skills []skill.Skill, name string, scope skill.Scope, projectDir string) (skill.Skill, bool) {
	cleanedProjectDir := ""
	if trimmed := strings.TrimSpace(projectDir); trimmed != "" {
		cleanedProjectDir = filepath.Clean(trimmed)
	}

	var fallback skill.Skill
	foundFallback := false

	for _, s := range skills {
		if s.Name != name {
			continue
		}
		if scope != "" && s.Scope != scope {
			continue
		}
		if cleanedProjectDir != "" && filepath.Clean(s.ProjectDir) != cleanedProjectDir {
			continue
		}
		if s.Scope == skill.ScopeProject {
			return s, true
		}
		if !foundFallback {
			fallback = s
			foundFallback = true
		}
	}

	return fallback, foundFallback
}

func readValidatedSkillFile(skillReg *skill.SkillRegistry, s skill.Skill) (string, error) {
	roots := allowedSkillRoots(skillReg, s)
	resolvedPath, err := config.ValidateWorkspacePath(roots, s.Path)
	if err != nil {
		return "", &ToolError{
			Code:    "skill_not_found",
			Message: fmt.Sprintf("skill %q path rejected: %v", s.Name, err),
			Err:     fmt.Errorf("%w: %w", ErrSkillNotFound, err),
		}
	}

	info, err := os.Stat(resolvedPath)
	if err != nil || !info.Mode().IsRegular() {
		return "", &ToolError{
			Code:    "skill_not_found",
			Message: fmt.Sprintf("skill %q file unavailable", s.Name),
			Err:     ErrSkillNotFound,
		}
	}
	if info.Size() > maxSkillReadBytes {
		return "", fmt.Errorf("skill %q exceeds max size (%d bytes)", s.Name, maxSkillReadBytes)
	}

	f, err := os.Open(resolvedPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxSkillReadBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxSkillReadBytes {
		return "", fmt.Errorf("skill %q exceeds max size (%d bytes)", s.Name, maxSkillReadBytes)
	}

	return string(data), nil
}

func allowedSkillRoots(skillReg *skill.SkillRegistry, s skill.Skill) []string {
	if s.Scope == skill.ScopeProject && s.ProjectDir != "" {
		return []string{
			filepath.Join(s.ProjectDir, ".agents", "skills"),
			filepath.Join(s.ProjectDir, ".claude", "commands"),
		}
	}
	if globalDir := skillReg.GlobalDir(); globalDir != "" {
		return []string{globalDir}
	}
	return nil
}
