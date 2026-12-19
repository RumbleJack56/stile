package plugin

import (
	"encoding/json"
	"io/fs"
	"testing"
)

func TestManifestName(t *testing.T) {
	b, err := files.ReadFile(".claude-plugin/plugin.json")
	if err != nil {
		t.Fatalf("read plugin.json: %v", err)
	}
	var m struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("parse plugin.json: %v", err)
	}
	if m.Name != "stile" {
		t.Fatalf("manifest name = %q, want %q", m.Name, "stile")
	}
}

func TestNoMcpJson(t *testing.T) {
	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == ".mcp.json" {
			t.Fatalf("unexpected .mcp.json at %s (violates D4)", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk plugin files: %v", err)
	}
}

func TestNoHooksDir(t *testing.T) {
	if _, err := fs.Stat(files, "hooks"); err == nil {
		t.Fatal("unexpected hooks/ directory in plugin (violates §14.1)")
	}
}
