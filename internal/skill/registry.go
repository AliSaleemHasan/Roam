package skill

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/config"
	"gopkg.in/yaml.v3"
)

const (
	maxSkillFileBytes = 256 << 10
	maxSkillWalkDepth = 3
)

type Scope string

const (
	ScopeGlobal  Scope = "global"
	ScopeProject Scope = "project"
)

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Scope       Scope  `json:"scope"`
	ProjectDir  string `json:"project_dir,omitempty"`
}

type Options struct {
	GlobalDir string
}

type SkillRegistry struct {
	globalDir string
}

type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

type skillKey struct {
	scope      Scope
	projectDir string
	name       string
}

func NewSkillRegistry(opts Options) *SkillRegistry {
	globalDir := strings.TrimSpace(opts.GlobalDir)
	if globalDir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			globalDir = filepath.Join(home, ".agents", "skills")
		}
	} else {
		globalDir = filepath.Clean(globalDir)
	}
	return &SkillRegistry{globalDir: globalDir}
}

func (r *SkillRegistry) GlobalDir() string {
	return r.globalDir
}

func (r *SkillRegistry) Scan(ctx context.Context, projectDirs []string) ([]Skill, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	seen := make(map[skillKey]struct{})
	var skills []Skill

	if r.globalDir != "" {
		r.scanDir(ctx, r.globalDir, ScopeGlobal, "", matchSkillFile, seen, &skills)
	}

	seenProjects := make(map[string]struct{}, len(projectDirs))
	for _, rawProjectDir := range projectDirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(rawProjectDir)
		if trimmed == "" {
			continue
		}
		projectDir := filepath.Clean(trimmed)
		if _, dup := seenProjects[projectDir]; dup {
			continue
		}
		seenProjects[projectDir] = struct{}{}

		r.scanDir(
			ctx,
			filepath.Join(projectDir, ".agents", "skills"),
			ScopeProject,
			projectDir,
			matchSkillFile,
			seen,
			&skills,
		)
		r.scanDir(
			ctx,
			filepath.Join(projectDir, ".claude", "commands"),
			ScopeProject,
			projectDir,
			matchMarkdownFile,
			seen,
			&skills,
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	sort.Slice(skills, func(i, j int) bool {
		if skills[i].Scope != skills[j].Scope {
			return skills[i].Scope < skills[j].Scope
		}
		if skills[i].ProjectDir != skills[j].ProjectDir {
			return skills[i].ProjectDir < skills[j].ProjectDir
		}
		if skills[i].Name != skills[j].Name {
			return skills[i].Name < skills[j].Name
		}
		return skills[i].Path < skills[j].Path
	})

	return skills, nil
}

func (r *SkillRegistry) scanDir(
	ctx context.Context,
	rootDir string,
	scope Scope,
	projectDir string,
	matcher func(string) bool,
	seen map[skillKey]struct{},
	out *[]Skill,
) {
	info, err := os.Stat(rootDir)
	if err != nil || !info.IsDir() {
		return
	}

	roots := []string{rootDir}
	visited := make(map[string]struct{})
	walkSkillDir(ctx, roots, rootDir, 0, scope, projectDir, matcher, visited, seen, out)
}

func walkSkillDir(
	ctx context.Context,
	roots []string,
	dir string,
	depth int,
	scope Scope,
	projectDir string,
	matcher func(string) bool,
	visited map[string]struct{},
	seen map[skillKey]struct{},
	out *[]Skill,
) {
	if ctx.Err() != nil {
		return
	}

	resolvedDir, err := config.ValidateWorkspacePath(roots, dir)
	if err != nil {
		return
	}
	if _, ok := visited[resolvedDir]; ok {
		return
	}
	visited[resolvedDir] = struct{}{}

	entries, err := os.ReadDir(resolvedDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		name := entry.Name()
		candidatePath := filepath.Join(dir, name)

		if entry.IsDir() {
			if depth < maxSkillWalkDepth {
				walkSkillDir(ctx, roots, candidatePath, depth+1, scope, projectDir, matcher, visited, seen, out)
			}
			continue
		}

		if entry.Type()&os.ModeSymlink != 0 {
			resolvedTarget, err := config.ValidateWorkspacePath(roots, candidatePath)
			if err != nil {
				continue
			}
			targetInfo, err := os.Stat(resolvedTarget)
			if err != nil {
				continue
			}
			if targetInfo.IsDir() {
				if depth < maxSkillWalkDepth {
					walkSkillDir(ctx, roots, candidatePath, depth+1, scope, projectDir, matcher, visited, seen, out)
				}
				continue
			}
		}

		if !matcher(name) {
			continue
		}

		fm, ok := readSkillFile(roots, candidatePath)
		if !ok {
			continue
		}

		key := skillKey{scope: scope, projectDir: projectDir, name: fm.Name}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}

		*out = append(*out, Skill{
			Name:        fm.Name,
			Description: fm.Description,
			Path:        filepath.Clean(candidatePath),
			Scope:       scope,
			ProjectDir:  projectDir,
		})
	}
}

func matchSkillFile(name string) bool {
	return name == "SKILL.md"
}

func matchMarkdownFile(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".md")
}

func readSkillFile(roots []string, path string) (skillFrontmatter, bool) {
	resolvedPath, err := config.ValidateWorkspacePath(roots, path)
	if err != nil {
		return skillFrontmatter{}, false
	}

	info, err := os.Stat(resolvedPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSkillFileBytes {
		return skillFrontmatter{}, false
	}

	f, err := os.Open(resolvedPath)
	if err != nil {
		return skillFrontmatter{}, false
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxSkillFileBytes+1))
	if err != nil || len(data) > maxSkillFileBytes {
		return skillFrontmatter{}, false
	}

	return parseSkillFrontmatter(data)
}

func parseSkillFrontmatter(data []byte) (skillFrontmatter, bool) {
	content := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return skillFrontmatter{}, false
	}

	rest := content[len("---\n"):]
	var yamlBlock string
	foundClose := false

	for offset := 0; offset <= len(rest); {
		nl := strings.IndexByte(rest[offset:], '\n')
		var line string
		var nextOffset int
		if nl == -1 {
			line = rest[offset:]
			nextOffset = len(rest) + 1
		} else {
			line = rest[offset : offset+nl]
			nextOffset = offset + nl + 1
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			yamlBlock = rest[:offset]
			foundClose = true
			break
		}
		offset = nextOffset
	}

	if !foundClose {
		return skillFrontmatter{}, false
	}

	var fm skillFrontmatter
	if err := yaml.Unmarshal([]byte(yamlBlock), &fm); err != nil {
		return skillFrontmatter{}, false
	}

	fm.Name = strings.TrimSpace(fm.Name)
	fm.Description = strings.TrimSpace(fm.Description)
	if fm.Name == "" {
		return skillFrontmatter{}, false
	}

	return fm, true
}
