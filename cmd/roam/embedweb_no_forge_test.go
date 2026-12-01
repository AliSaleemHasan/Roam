//go:build embedweb

package main

import (
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/AliSaleemHasan/roam/internal/webui"
)

func TestEmbeddedPWAContainsNoForgeFields(t *testing.T) {
	if webui.Dist == nil {
		t.Fatal("webui.Dist is nil under -tags embedweb")
	}

	forbidden := []string{
		"forge" + "_type",
		"forge" + "_remote",
	}

	var jsFiles, htmlFiles int
	err := fs.WalkDir(webui.Dist, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(path.Ext(p))
		switch ext {
		case ".js":
			jsFiles++
		case ".html":
			htmlFiles++
		default:
			return nil
		}

		data, err := fs.ReadFile(webui.Dist, p)
		if err != nil {
			return err
		}
		if len(data) == 0 {
			t.Errorf("embedded PWA file %q is empty", p)
			return nil
		}

		content := string(data)
		for _, token := range forbidden {
			if strings.Contains(content, token) {
				t.Errorf("embedded PWA file %q still contains removed field %q", p, token)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk webui.Dist: %v", err)
	}

	if jsFiles == 0 || htmlFiles == 0 {
		t.Fatalf("embedded PWA bundle is incomplete: found %d .js files and %d .html files", jsFiles, htmlFiles)
	}
}
