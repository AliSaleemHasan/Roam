package skill

import (
	"io"
	"os"
	"strings"

	"github.com/AliSaleemHasan/roam/internal/config"
	"gopkg.in/yaml.v3"
)

const maxSkillFileBytes = 256 << 10

type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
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
