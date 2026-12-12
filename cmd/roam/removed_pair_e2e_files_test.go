package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRemovedPairQueryE2EFilesStayDeleted fails while either end-to-end file
// that still waits for the removed printed /pair?code= URL is present.
func TestRemovedPairQueryE2EFilesStayDeleted(t *testing.T) {
	root := removedPairE2ERepoRoot(t)
	removed := []string{
		filepath.Join("test", "e2e", "journey_handoff_test.go"),
		filepath.Join("test", "e2e", "security_test.go"),
	}
	for _, rel := range removed {
		_, err := os.Stat(filepath.Join(root, rel))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Errorf("%s: stat: %v", rel, err)
			continue
		}
		t.Errorf("%s still exists; it requires the removed printed /pair?code= URL", rel)
	}
}

func removedPairE2ERepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod from %s", dir)
		}
		dir = parent
	}
}
