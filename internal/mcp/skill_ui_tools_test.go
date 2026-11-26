package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/AliSaleemHasan/roam/internal/skill"
)

func writeSkillFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestRegisterSkillTools_RegistersListAndReadWithValidSchemas(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	skillReg := skill.NewSkillRegistry(skill.Options{GlobalDir: t.TempDir()})

	if err := RegisterSkillTools(reg, SkillToolsConfig{
		Registry:    skillReg,
		ProjectDirs: []string{t.TempDir()},
	}); err != nil {
		t.Fatalf("RegisterSkillTools failed: %v", err)
	}

	expected := []string{"skill.list", "skill.read"}
	schemas := reg.ListSchemas()
	if len(schemas) != len(expected) {
		t.Fatalf("expected %d skill tools, got %d", len(expected), len(schemas))
	}
	for i, name := range expected {
		if schemas[i].Name != name {
			t.Errorf("schema[%d]: expected %q, got %q", i, name, schemas[i].Name)
		}
		if schemas[i].Description == "" {
			t.Errorf("schema %q has empty description", name)
		}
		var obj map[string]any
		if err := json.Unmarshal(schemas[i].InputSchema, &obj); err != nil {
			t.Errorf("schema %q has invalid inputSchema JSON: %v", name, err)
		}
		if obj["type"] != "object" {
			t.Errorf("schema %q inputSchema.type = %v, want object", name, obj["type"])
		}
	}
}

func TestSkillTools_ListAndReadWithinSkillRoots(t *testing.T) {
	globalDir := filepath.Join(t.TempDir(), "global-skills")
	projectDir := filepath.Join(t.TempDir(), "project-a")
	outsideDir := t.TempDir()

	globalSkillBody := "---\nname: global-audit\ndescription: Audit repository safety\n---\n# Global Audit\nCheck invariants.\n"
	projectSkillBody := "---\nname: project-deploy\ndescription: Deploy project safely\n---\n# Project Deploy\nRun checks first.\n"
	outsideSecret := "---\nname: escaped-skill\ndescription: Should never be read\n---\nTOP_SECRET_OUTSIDE_ROOT\n"

	writeSkillFixture(t, filepath.Join(globalDir, "audit", "SKILL.md"), globalSkillBody)
	writeSkillFixture(t, filepath.Join(projectDir, ".agents", "skills", "deploy", "SKILL.md"), projectSkillBody)

	outsidePath := filepath.Join(outsideDir, "SKILL.md")
	writeSkillFixture(t, outsidePath, outsideSecret)

	escapeLinkDir := filepath.Join(projectDir, ".agents", "skills", "escaped")
	if err := os.MkdirAll(escapeLinkDir, 0o755); err != nil {
		t.Fatalf("mkdir escapeLinkDir: %v", err)
	}
	if err := os.Symlink(outsidePath, filepath.Join(escapeLinkDir, "SKILL.md")); err != nil {
		t.Fatalf("symlink outside skill: %v", err)
	}

	reg := NewToolRegistry(5 * time.Second)
	skillReg := skill.NewSkillRegistry(skill.Options{GlobalDir: globalDir})
	if err := RegisterSkillTools(reg, SkillToolsConfig{
		Registry:    skillReg,
		ProjectDirs: []string{projectDir},
	}); err != nil {
		t.Fatalf("RegisterSkillTools: %v", err)
	}

	ctx := context.Background()

	listRaw, err := reg.Invoke(ctx, "skill.list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("skill.list failed: %v", err)
	}
	var listed []skill.Skill
	if err := json.Unmarshal(listRaw, &listed); err != nil {
		t.Fatalf("unmarshal skill.list: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("expected 2 discovered skills, got %d: %+v", len(listed), listed)
	}
	for _, s := range listed {
		if s.Name == "escaped-skill" {
			t.Fatalf("symlink-escaped skill leaked into skill.list: %+v", s)
		}
	}

	readRaw, err := reg.Invoke(ctx, "skill.read", json.RawMessage(`{"name":"project-deploy"}`))
	if err != nil {
		t.Fatalf("skill.read valid skill failed: %v", err)
	}
	var out SkillReadOutput
	if err := json.Unmarshal(readRaw, &out); err != nil {
		t.Fatalf("unmarshal skill.read: %v", err)
	}
	if out.Name != "project-deploy" || out.Scope != skill.ScopeProject {
		t.Errorf("unexpected skill metadata: %+v", out)
	}
	if out.Content != projectSkillBody {
		t.Errorf("skill content mismatch:\ngot:  %q\nwant: %q", out.Content, projectSkillBody)
	}

	for _, badArgs := range []string{
		`{"name":"escaped-skill"}`,
		`{"name":"../../SKILL.md"}`,
		`{"name":"` + filepath.ToSlash(outsidePath) + `"}`,
	} {
		_, err := reg.Invoke(ctx, "skill.read", json.RawMessage(badArgs))
		if err == nil {
			t.Fatalf("skill.read(%s) unexpectedly succeeded", badArgs)
		}
		var toolErr *ToolError
		if !errors.As(err, &toolErr) {
			t.Fatalf("skill.read(%s): expected *ToolError, got %T (%v)", badArgs, err, err)
		}
	}
}

func TestRegisterUITools_RegistersAllThreeWithValidSchemas(t *testing.T) {
	reg := NewToolRegistry(5 * time.Second)
	sink := UIBlockSinkFunc(func(context.Context, UIBlockEvent) error { return nil })

	if err := RegisterUITools(reg, UIToolsConfig{Sink: sink}); err != nil {
		t.Fatalf("RegisterUITools failed: %v", err)
	}

	expected := []string{
		"ui.show_code_blob",
		"ui.show_diff_hunk",
		"ui.show_markdown",
	}
	schemas := reg.ListSchemas()
	if len(schemas) != len(expected) {
		t.Fatalf("expected %d ui tools, got %d", len(expected), len(schemas))
	}
	for i, name := range expected {
		if schemas[i].Name != name {
			t.Errorf("schema[%d]: expected %q, got %q", i, name, schemas[i].Name)
		}
		if schemas[i].Description == "" {
			t.Errorf("schema %q has empty description", name)
		}
		var obj map[string]any
		if err := json.Unmarshal(schemas[i].InputSchema, &obj); err != nil {
			t.Errorf("schema %q has invalid inputSchema JSON: %v", name, err)
		}
		if obj["type"] != "object" {
			t.Errorf("schema %q inputSchema.type = %v, want object", name, obj["type"])
		}
	}
}

func TestUITools_EmitValidatedBlockEventsToSink(t *testing.T) {
	var emitted []UIBlockEvent
	sink := UIBlockSinkFunc(func(_ context.Context, ev UIBlockEvent) error {
		emitted = append(emitted, ev)
		return nil
	})

	reg := NewToolRegistry(5 * time.Second)
	if err := RegisterUITools(reg, UIToolsConfig{Sink: sink}); err != nil {
		t.Fatalf("RegisterUITools: %v", err)
	}

	ctx := context.Background()

	// 1. ui.show_code_blob
	codeRaw, err := reg.Invoke(ctx, "ui.show_code_blob", json.RawMessage(`{
		"path": "internal/mcp/registry.go",
		"language": "go",
		"title": "Registry Invoke",
		"start_line": 180,
		"content": "func (r *ToolRegistry) Invoke() {}"
	}`))
	if err != nil {
		t.Fatalf("ui.show_code_blob failed: %v", err)
	}
	var codeOut UIBlockOutput
	if err := json.Unmarshal(codeRaw, &codeOut); err != nil {
		t.Fatalf("unmarshal code_blob output: %v", err)
	}
	if !codeOut.Emitted || codeOut.Kind != EventKindBlock || codeOut.BlockType != UIBlockCodeBlob || codeOut.Truncated {
		t.Errorf("unexpected code_blob output: %+v", codeOut)
	}

	// 2. ui.show_diff_hunk
	diffRaw, err := reg.Invoke(ctx, "ui.show_diff_hunk", json.RawMessage(`{
		"path": "internal/mcp/registry.go",
		"title": "Add timeout guard",
		"hunk": "@@ -1,2 +1,2 @@\n-old\n+new\n"
	}`))
	if err != nil {
		t.Fatalf("ui.show_diff_hunk failed: %v", err)
	}
	var diffOut UIBlockOutput
	if err := json.Unmarshal(diffRaw, &diffOut); err != nil {
		t.Fatalf("unmarshal diff_hunk output: %v", err)
	}
	if !diffOut.Emitted || diffOut.Kind != EventKindBlock || diffOut.BlockType != UIBlockDiffHunk || diffOut.Truncated {
		t.Errorf("unexpected diff_hunk output: %+v", diffOut)
	}

	// 3. ui.show_markdown
	mdRaw, err := reg.Invoke(ctx, "ui.show_markdown", json.RawMessage(`{
		"title": "Summary",
		"content": "## Done\n- All checks green"
	}`))
	if err != nil {
		t.Fatalf("ui.show_markdown failed: %v", err)
	}
	var mdOut UIBlockOutput
	if err := json.Unmarshal(mdRaw, &mdOut); err != nil {
		t.Fatalf("unmarshal markdown output: %v", err)
	}
	if !mdOut.Emitted || mdOut.Kind != EventKindBlock || mdOut.BlockType != UIBlockMarkdown || mdOut.Truncated {
		t.Errorf("unexpected markdown output: %+v", mdOut)
	}

	if len(emitted) != 3 {
		t.Fatalf("expected 3 emitted events, got %d", len(emitted))
	}

	if emitted[0].Kind != EventKindBlock || emitted[0].BlockType != UIBlockCodeBlob ||
		emitted[0].Path != "internal/mcp/registry.go" || emitted[0].Language != "go" ||
		emitted[0].StartLine != 180 || emitted[0].Content != "func (r *ToolRegistry) Invoke() {}" || emitted[0].Truncated {
		t.Errorf("unexpected code_blob event: %+v", emitted[0])
	}
	if emitted[1].Kind != EventKindBlock || emitted[1].BlockType != UIBlockDiffHunk ||
		emitted[1].Path != "internal/mcp/registry.go" || emitted[1].Content != "@@ -1,2 +1,2 @@\n-old\n+new\n" || emitted[1].Truncated {
		t.Errorf("unexpected diff_hunk event: %+v", emitted[1])
	}
	if emitted[2].Kind != EventKindBlock || emitted[2].BlockType != UIBlockMarkdown ||
		emitted[2].Title != "Summary" || emitted[2].Content != "## Done\n- All checks green" || emitted[2].Truncated {
		t.Errorf("unexpected markdown event: %+v", emitted[2])
	}

	// Invalid arguments must fail validation and not emit to sink.
	_, err = reg.Invoke(ctx, "ui.show_diff_hunk", json.RawMessage(`{"path":"a.go","hunk":"   "}`))
	if err == nil {
		t.Fatal("expected error for whitespace-only diff hunk")
	}
	var toolErr *ToolError
	if !errors.As(err, &toolErr) || toolErr.Code != "invalid_arguments" {
		t.Errorf("expected invalid_arguments ToolError, got %v", err)
	}
	if len(emitted) != 3 {
		t.Errorf("invalid tool call should not emit event; emitted count = %d", len(emitted))
	}
}

func TestUITools_TruncatesOversizePayloadAt256KB(t *testing.T) {
	var emitted []UIBlockEvent
	sink := UIBlockSinkFunc(func(_ context.Context, ev UIBlockEvent) error {
		emitted = append(emitted, ev)
		return nil
	})

	reg := NewToolRegistry(5 * time.Second)
	if err := RegisterUITools(reg, UIToolsConfig{Sink: sink}); err != nil {
		t.Fatalf("RegisterUITools: %v", err)
	}

	// Build a ~300 KB multi-byte UTF-8 payload to verify both byte cap and UTF-8 safety.
	oversizeContent := strings.Repeat("hello-é-🚀\n", 26000)
	if len(oversizeContent) <= MaxUIBlockBytes {
		t.Fatalf("test fixture must exceed MaxUIBlockBytes (%d), got %d", MaxUIBlockBytes, len(oversizeContent))
	}

	args, err := json.Marshal(map[string]any{
		"path":     "big.go",
		"language": "go",
		"content":  oversizeContent,
	})
	if err != nil {
		t.Fatalf("marshal oversize args: %v", err)
	}

	rawOut, err := reg.Invoke(context.Background(), "ui.show_code_blob", args)
	if err != nil {
		t.Fatalf("ui.show_code_blob oversize failed: %v", err)
	}
	var out UIBlockOutput
	if err := json.Unmarshal(rawOut, &out); err != nil {
		t.Fatalf("unmarshal oversize output: %v", err)
	}
	if !out.Emitted || !out.Truncated {
		t.Fatalf("expected emitted=true and truncated=true, got %+v", out)
	}
	if out.OriginalBytes <= MaxUIBlockBytes {
		t.Errorf("expected original_bytes > %d, got %d", MaxUIBlockBytes, out.OriginalBytes)
	}

	if len(emitted) != 1 {
		t.Fatalf("expected 1 emitted event, got %d", len(emitted))
	}
	ev := emitted[0]
	if ev.Kind != EventKindBlock || ev.BlockType != UIBlockCodeBlob || !ev.Truncated {
		t.Fatalf("expected truncated event.block code_blob, got %+v", ev)
	}
	if ev.OriginalBytes <= MaxUIBlockBytes {
		t.Errorf("expected event original_bytes > %d, got %d", MaxUIBlockBytes, ev.OriginalBytes)
	}
	if !utf8.ValidString(ev.Content) {
		t.Error("truncated content split a multi-byte UTF-8 rune")
	}
	if len(ev.Content) == 0 || !strings.HasPrefix(oversizeContent, ev.Content) {
		t.Error("truncated content is not a non-empty prefix of the original content")
	}

	encoded, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("marshal emitted UIBlockEvent: %v", err)
	}
	if len(encoded) > MaxUIBlockBytes {
		t.Errorf("marshaled UIBlockEvent size %d exceeds MaxUIBlockBytes (%d)", len(encoded), MaxUIBlockBytes)
	}
}
