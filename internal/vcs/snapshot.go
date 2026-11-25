package vcs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

const binaryProbeBytes = 8000

type UntrackedFile struct {
	Path      string `json:"path"`
	Content   string `json:"content,omitempty"`
	Binary    bool   `json:"binary,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

type Snapshot struct {
	HeadSHA           string          `json:"head_sha"`
	DiffPatch         string          `json:"diff_patch"`
	ChangedFiles      []string        `json:"changed_files"`
	UntrackedManifest []UntrackedFile `json:"untracked_manifest"`
	Truncated         bool            `json:"truncated"`
}

func CaptureSnapshot(ctx context.Context, workdir string, maxBytes int) (Snapshot, error) {
	if err := validateRepoDir(workdir); err != nil {
		return Snapshot{}, err
	}

	driver := NewGitDriver()
	limit := driver.effectiveLimit(maxBytes)

	headSHA, err := driver.HeadSHA(ctx, workdir)
	if err != nil {
		return Snapshot{}, err
	}

	trackedOut, _, err := driver.runBounded(ctx, workdir, driver.localTimeout, maxMetadataBytes, "diff", "--name-only", "-z", "HEAD")
	if err != nil {
		return Snapshot{}, err
	}
	trackedPaths := parseNulPaths(trackedOut)

	untrackedOut, _, err := driver.runBounded(ctx, workdir, driver.localTimeout, maxMetadataBytes, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return Snapshot{}, err
	}
	untrackedPaths := parseNulPaths(untrackedOut)
	slices.Sort(untrackedPaths)

	diffOut, diffTruncated, err := driver.runBounded(ctx, workdir, driver.localTimeout, limit, "diff", "HEAD")
	if err != nil {
		return Snapshot{}, err
	}

	remaining := limit - len(diffOut)
	truncated := diffTruncated

	manifest := make([]UntrackedFile, 0, len(untrackedPaths))
	if len(untrackedPaths) > 0 {
		canonicalRoot, err := canonicalizePath(workdir)
		if err != nil {
			return Snapshot{}, err
		}
		root, err := os.OpenRoot(canonicalRoot)
		if err != nil {
			return Snapshot{}, fmt.Errorf("vcs: open workdir root: %w", err)
		}
		defer root.Close()

		for _, relPath := range untrackedPaths {
			if err := ctx.Err(); err != nil {
				return Snapshot{}, err
			}
			entry, consumed, entryTruncated, ok, err := readUntrackedFile(root, relPath, remaining)
			if err != nil {
				return Snapshot{}, err
			}
			if !ok {
				continue
			}
			manifest = append(manifest, entry)
			if entryTruncated {
				truncated = true
				remaining = 0
			} else {
				remaining -= consumed
			}
		}
	}

	return Snapshot{
		HeadSHA:           headSHA,
		DiffPatch:         string(diffOut),
		ChangedFiles:      mergeUniqueSorted(trackedPaths, untrackedPaths),
		UntrackedManifest: manifest,
		Truncated:         truncated,
	}, nil
}

func readUntrackedFile(root *os.Root, relPath string, remaining int) (UntrackedFile, int, bool, bool, error) {
	if err := validatePath(relPath); err != nil {
		return UntrackedFile{}, 0, false, false, nil
	}

	nativeRel := filepath.FromSlash(relPath)
	f, err := root.Open(nativeRel)
	if err != nil {
		return UntrackedFile{}, 0, false, false, nil
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return UntrackedFile{}, 0, false, false, nil
	}

	readBudget := max(remaining+1, binaryProbeBytes)
	data, err := io.ReadAll(io.LimitReader(f, int64(readBudget)))
	if err != nil {
		return UntrackedFile{}, 0, false, false, fmt.Errorf("vcs: read untracked file %q: %w", relPath, err)
	}

	if len(data) == 0 {
		return UntrackedFile{Path: relPath}, 0, false, true, nil
	}

	probeLen := min(len(data), binaryProbeBytes)
	probePartial := probeLen < len(data) || len(data) == readBudget
	if isBinary(data[:probeLen], probePartial) {
		return UntrackedFile{Path: relPath, Binary: true}, 0, false, true, nil
	}

	if remaining <= 0 {
		return UntrackedFile{Path: relPath, Truncated: true}, 0, true, true, nil
	}

	if len(data) > remaining {
		excerpt := trimIncompleteUTF8(data[:remaining])
		return UntrackedFile{
			Path:      relPath,
			Content:   string(excerpt),
			Truncated: true,
		}, len(excerpt), true, true, nil
	}

	return UntrackedFile{
		Path:    relPath,
		Content: string(data),
	}, len(data), false, true, nil
}

func isBinary(sample []byte, partial bool) bool {
	if len(sample) == 0 {
		return false
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	check := sample
	if partial {
		check = trimIncompleteUTF8(sample)
	}
	return !utf8.Valid(check)
}

func trimIncompleteUTF8(b []byte) []byte {
	for i := 1; i <= 3 && i <= len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			if !utf8.FullRune(b[len(b)-i:]) {
				return b[:len(b)-i]
			}
			break
		}
	}
	return b
}

func parseNulPaths(out []byte) []string {
	if len(out) == 0 {
		return nil
	}
	tokens := bytes.Split(out, []byte{0})
	paths := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if len(tok) == 0 {
			continue
		}
		paths = append(paths, string(tok))
	}
	return paths
}

func mergeUniqueSorted(a, b []string) []string {
	merged := make([]string, 0, len(a)+len(b))
	merged = append(merged, a...)
	merged = append(merged, b...)
	slices.Sort(merged)
	return slices.Compact(merged)
}
