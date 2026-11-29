package config_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/config"
	"gopkg.in/yaml.v3"
)

func TestLoadDirAgentModels(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "agents.yaml", `
agents:
  - id: claude
    protocol: acp
    command: claude
    models:
      - claude-sonnet
      - claude-opus
`)

	bundle, err := config.LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir() rejected agent models: %v", err)
	}
	if len(bundle.Agents) != 1 {
		t.Fatalf("len(agents) = %d, want 1", len(bundle.Agents))
	}
	if bundle.Agents[0].ID != "claude" || bundle.Agents[0].Command != "claude" {
		t.Fatalf("loaded agent = %+v, want id claude command claude", bundle.Agents[0])
	}

	raw, err := yaml.Marshal(bundle.Agents[0])
	if err != nil {
		t.Fatalf("marshal agent: %v", err)
	}
	var decoded map[string]any
	if err := yaml.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal marshaled agent: %v\n%s", err, raw)
	}
	got, ok := decoded["models"].([]any)
	want := []any{"claude-sonnet", "claude-opus"}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("marshaled agent models = %#v, want %#v\n%s", decoded["models"], want, raw)
	}
}

func TestLoadDirRejectsUnknownAgentField(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, "agents.yaml", `
agents:
  - id: claude
    protocol: acp
    command: claude
    not_a_real_field: true
`)

	_, err := config.LoadDir(dir)
	if err == nil {
		t.Fatal("LoadDir() accepted unknown agent field not_a_real_field")
	}
	if !strings.Contains(err.Error(), "not_a_real_field") {
		t.Fatalf("error %q does not mention not_a_real_field", err)
	}
}
