package main

import (
	"context"
	"strings"
	"testing"
)

func TestInitHelpOmitsTilde(t *testing.T) {
	_, stdout, stderr := runCmd(context.Background(), "init", "--help")
	out := stdout + stderr
	if strings.Contains(out, "~/") {
		t.Errorf("roam init --help must not contain ~/:\n%s", out)
	}
	lower := strings.ToLower(out)
	mentionsConfigDir := strings.Contains(lower, "configuration directory") ||
		strings.Contains(lower, "config directory") ||
		(strings.Contains(lower, ".roam") && strings.Contains(lower, "directory"))
	if !mentionsConfigDir {
		t.Errorf("roam init --help must mention the config directory:\n%s", out)
	}
}
