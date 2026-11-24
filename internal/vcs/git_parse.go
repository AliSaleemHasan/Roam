package vcs

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

func parsePorcelainStatus(out []byte) StatusResult {
	res := StatusResult{}
	tokens := bytes.Split(out, []byte{0})
	for i := 0; i < len(tokens); i++ {
		entry := string(tokens[i])
		if entry == "" {
			continue
		}
		if strings.HasPrefix(entry, "## ") {
			res.Branch = parseStatusBranch(strings.TrimPrefix(entry, "## "))
			continue
		}
		if len(entry) < 4 {
			continue
		}
		xy := entry[:2]
		path := entry[3:]
		if xy[0] == 'R' || xy[0] == 'C' || xy[1] == 'R' || xy[1] == 'C' {
			i++
		}
		res.Files = append(res.Files, FileStatus{
			Path:   path,
			Status: mapPorcelainStatus(xy),
		})
	}
	return res
}

func parseStatusBranch(raw string) string {
	raw = strings.TrimPrefix(raw, "No commits yet on ")
	raw = strings.TrimPrefix(raw, "Initial commit on ")
	if idx := strings.Index(raw, "..."); idx >= 0 {
		raw = raw[:idx]
	}
	if raw == "HEAD (no branch)" {
		return ""
	}
	return raw
}

func mapPorcelainStatus(xy string) string {
	switch xy {
	case "??":
		return "untracked"
	case "!!":
		return "ignored"
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return "conflicted"
	}
	x, y := xy[0], xy[1]
	switch {
	case x == 'R' || y == 'R':
		return "renamed"
	case x == 'C' || y == 'C':
		return "copied"
	case x == 'A' || y == 'A':
		return "added"
	case x == 'D' || y == 'D':
		return "deleted"
	case x == 'M' || y == 'M' || x == 'T' || y == 'T':
		return "modified"
	default:
		return "modified"
	}
}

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
