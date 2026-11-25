package vcs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/vcs"
)

func TestCaptureSnapshotTrackedAndUntrackedWithoutMutatingIndex(t *testing.T) {
	repoDir := initTestRepo(t, map[string]string{
		"README.md": "line1\nline2\nline3\n",
		"keep.txt":  "unchanged\n",
	})

	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("line1\nline2-updated\nline3\n"), 0o644); err != nil {
		t.Fatalf("write modified README.md: %v", err)
	}
	untrackedPath := filepath.Join(repoDir, "notes", "todo.txt")
	if err := os.MkdirAll(filepath.Dir(untrackedPath), 0o755); err != nil {
		t.Fatalf("mkdir notes: %v", err)
	}
	const untrackedBody = "first task\nsecond task\n"
	if err := os.WriteFile(untrackedPath, []byte(untrackedBody), 0o644); err != nil {
		t.Fatalf("write untracked file: %v", err)
	}

	indexPath := filepath.Join(repoDir, ".git", "index")
	beforeIndex, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read .git/index before snapshot: %v", err)
	}
	beforeStatus := runGit(t, repoDir, "status", "--porcelain")
	wantHead := runGit(t, repoDir, "rev-parse", "HEAD")

	snap, err := vcs.CaptureSnapshot(context.Background(), repoDir, 0)
	if err != nil {
		t.Fatalf("CaptureSnapshot failed: %v", err)
	}

	if snap.HeadSHA != wantHead {
		t.Errorf("HeadSHA = %q, want %q", snap.HeadSHA, wantHead)
	}
	if snap.Truncated {
		t.Errorf("Truncated = true, want false for small snapshot")
	}
	if !strings.Contains(snap.DiffPatch, "-line2") || !strings.Contains(snap.DiffPatch, "+line2-updated") {
		t.Errorf("DiffPatch missing expected tracked diff hunks:\n%s", snap.DiffPatch)
	}

	wantChanged := []string{"README.md", "notes/todo.txt"}
	if !reflect.DeepEqual(snap.ChangedFiles, wantChanged) {
		t.Errorf("ChangedFiles = %v, want %v", snap.ChangedFiles, wantChanged)
	}

	if len(snap.UntrackedManifest) != 1 {
		t.Fatalf("UntrackedManifest len = %d, want 1; got %+v", len(snap.UntrackedManifest), snap.UntrackedManifest)
	}
	gotEntry := snap.UntrackedManifest[0]
	if gotEntry.Path != "notes/todo.txt" || gotEntry.Content != untrackedBody || gotEntry.Binary || gotEntry.Truncated {
		t.Errorf("UntrackedManifest[0] = %+v, want text entry for notes/todo.txt", gotEntry)
	}

	rawJSON, err := json.Marshal(snap.UntrackedManifest)
	if err != nil {
		t.Fatalf("json.Marshal(UntrackedManifest) failed: %v", err)
	}
	var decoded []vcs.UntrackedFile
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("json.Unmarshal(UntrackedManifest) failed: %v", err)
	}
	if !reflect.DeepEqual(decoded, snap.UntrackedManifest) {
		t.Errorf("UntrackedManifest JSON round-trip mismatch: got %+v, want %+v", decoded, snap.UntrackedManifest)
	}

	afterIndex, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read .git/index after snapshot: %v", err)
	}
	if !bytes.Equal(beforeIndex, afterIndex) {
		t.Errorf("CaptureSnapshot mutated .git/index")
	}
	afterStatus := runGit(t, repoDir, "status", "--porcelain")
	if afterStatus != beforeStatus {
		t.Errorf("git status changed after CaptureSnapshot:\nbefore:\n%s\nafter:\n%s", beforeStatus, afterStatus)
	}
}

func TestCaptureSnapshotSkipsBinariesAndExcludesGitignored(t *testing.T) {
	repoDir := initTestRepo(t, map[string]string{
		".gitignore": "node_modules/\n.env\n",
		"main.go":    "package main\n",
	})

	ignoredModule := filepath.Join(repoDir, "node_modules", "pkg", "index.js")
	if err := os.MkdirAll(filepath.Dir(ignoredModule), 0o755); err != nil {
		t.Fatalf("mkdir node_modules: %v", err)
	}
	if err := os.WriteFile(ignoredModule, []byte("module.exports = 1;\n"), 0o644); err != nil {
		t.Fatalf("write ignored module: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, ".env"), []byte("SECRET_KEY=supersecret\n"), 0o644); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	binaryPayload := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R', 0x00, 0xff}
	binPath := filepath.Join(repoDir, "assets", "logo.bin")
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	if err := os.WriteFile(binPath, binaryPayload, 0o644); err != nil {
		t.Fatalf("write binary file: %v", err)
	}

	const textBody = "plain text note\n"
	if err := os.WriteFile(filepath.Join(repoDir, "hello.txt"), []byte(textBody), 0o644); err != nil {
		t.Fatalf("write hello.txt: %v", err)
	}

	snap, err := vcs.CaptureSnapshot(context.Background(), repoDir, 0)
	if err != nil {
		t.Fatalf("CaptureSnapshot failed: %v", err)
	}

	for _, ignored := range []string{"node_modules/pkg/index.js", ".env"} {
		if slices.Contains(snap.ChangedFiles, ignored) {
			t.Errorf("ChangedFiles unexpectedly included gitignored file %q: %v", ignored, snap.ChangedFiles)
		}
	}
	if strings.Contains(snap.DiffPatch, "SECRET_KEY") {
		t.Errorf("DiffPatch leaked gitignored .env content")
	}

	byPath := make(map[string]vcs.UntrackedFile, len(snap.UntrackedManifest))
	for _, entry := range snap.UntrackedManifest {
		byPath[entry.Path] = entry
	}
	if _, found := byPath["node_modules/pkg/index.js"]; found {
		t.Errorf("UntrackedManifest unexpectedly included node_modules/pkg/index.js")
	}
	if _, found := byPath[".env"]; found {
		t.Errorf("UntrackedManifest unexpectedly included .env")
	}

	txt, ok := byPath["hello.txt"]
	if !ok {
		t.Fatalf("UntrackedManifest missing hello.txt; got %+v", snap.UntrackedManifest)
	}
	if txt.Binary || txt.Content != textBody {
		t.Errorf("hello.txt entry = %+v, want non-binary with content %q", txt, textBody)
	}

	bin, ok := byPath["assets/logo.bin"]
	if !ok {
		t.Fatalf("UntrackedManifest missing assets/logo.bin metadata entry; got %+v", snap.UntrackedManifest)
	}
	if !bin.Binary || bin.Content != "" {
		t.Errorf("assets/logo.bin entry = %+v, want Binary=true and empty Content", bin)
	}

	rawJSON, err := json.Marshal(snap.UntrackedManifest)
	if err != nil {
		t.Fatalf("json.Marshal(UntrackedManifest) failed: %v", err)
	}
	if strings.Contains(string(rawJSON), "SECRET_KEY") || strings.Contains(string(rawJSON), "IHDR") {
		t.Errorf("UntrackedManifest JSON leaked ignored or binary payload: %s", string(rawJSON))
	}
}

func TestCaptureSnapshotTruncatesDeterministicallyAtMaxBytes(t *testing.T) {
	initial := strings.Repeat("old-tracked-line-0123456789\n", 80)
	repoDir := initTestRepo(t, map[string]string{
		"tracked.txt": initial,
	})

	updated := strings.Repeat("new-tracked-line-9876543210\n", 80)
	if err := os.WriteFile(filepath.Join(repoDir, "tracked.txt"), []byte(updated), 0o644); err != nil {
		t.Fatalf("write tracked.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "a_large.txt"), []byte(strings.Repeat("alpha-untracked-0123456789\n", 80)), 0o644); err != nil {
		t.Fatalf("write a_large.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "z_large.txt"), []byte(strings.Repeat("zeta-untracked-9876543210\n", 80)), 0o644); err != nil {
		t.Fatalf("write z_large.txt: %v", err)
	}

	const maxBytes = 512
	snap1, err := vcs.CaptureSnapshot(context.Background(), repoDir, maxBytes)
	if err != nil {
		t.Fatalf("first CaptureSnapshot failed: %v", err)
	}
	snap2, err := vcs.CaptureSnapshot(context.Background(), repoDir, maxBytes)
	if err != nil {
		t.Fatalf("second CaptureSnapshot failed: %v", err)
	}

	if !snap1.Truncated {
		t.Errorf("Truncated = false, want true when diff + untracked content exceeds %d bytes", maxBytes)
	}

	totalBytes := len(snap1.DiffPatch)
	for _, entry := range snap1.UntrackedManifest {
		totalBytes += len(entry.Content)
	}
	if totalBytes == 0 || totalBytes > maxBytes {
		t.Errorf("captured payload bytes = %d, want in (0, %d]", totalBytes, maxBytes)
	}

	wantChanged := []string{"a_large.txt", "tracked.txt", "z_large.txt"}
	if !reflect.DeepEqual(snap1.ChangedFiles, wantChanged) {
		t.Errorf("ChangedFiles = %v, want %v preserved even when truncated", snap1.ChangedFiles, wantChanged)
	}

	if !reflect.DeepEqual(snap1, snap2) {
		t.Errorf("CaptureSnapshot was non-deterministic across identical runs:\nrun1=%+v\nrun2=%+v", snap1, snap2)
	}
}
