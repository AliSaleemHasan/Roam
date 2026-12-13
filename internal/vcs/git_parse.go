package vcs

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

func parseNumstat(out []byte) ([]FileDiffStat, error) {
	var stats []FileDiffStat
	tokens := bytes.Split(out, []byte{0})
	for i := 0; i < len(tokens); i++ {
		tok := string(tokens[i])
		if tok == "" {
			continue
		}
		parts := strings.SplitN(tok, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		addStr, delStr, path := parts[0], parts[1], parts[2]
		if path == "" {
			if i+2 >= len(tokens) {
				break
			}
			path = string(tokens[i+2])
			i += 2
		}
		stat := FileDiffStat{Path: path}
		if addStr == "-" && delStr == "-" {
			stat.Binary = true
		} else {
			adds, err := strconv.Atoi(addStr)
			if err != nil {
				return nil, fmt.Errorf("parse diff additions for %q: %w", path, err)
			}
			dels, err := strconv.Atoi(delStr)
			if err != nil {
				return nil, fmt.Errorf("parse diff deletions for %q: %w", path, err)
			}
			stat.Additions = adds
			stat.Deletions = dels
		}
		stats = append(stats, stat)
	}
	return stats, nil
}
