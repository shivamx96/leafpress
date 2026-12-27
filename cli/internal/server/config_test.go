package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shivamx96/leafpress/cli/internal/build"
	"github.com/shivamx96/leafpress/core/config"
)

func writePreviewFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestSelectedConfigWinsRenameBatch(t *testing.T) {
	t.Chdir(t.TempDir())
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	selected := filepath.Join(root, "preview.json")
	writePreviewFile(t, "note.md", "Unmarked note")
	writePreviewFile(t, "leafpress.json", "{}")
	cfg := config.Default()
	builder := build.New(cfg, build.Options{ConfigPath: selected, Offline: true})
	if _, err := builder.Build(); err != nil {
		t.Fatal(err)
	}
	s := New(cfg, builder, Options{})
	if err := os.Rename("note.md", "moved.md"); err != nil {
		t.Fatal(err)
	}
	pending := map[string]build.ChangeType{
		filepath.Join(root, "note.md"): build.ChangeRename,
		selected:                       build.ChangeModify,
	}
	writePreviewFile(t, selected, "{")
	s.rebuildPending(pending)
	if len(pending) == 0 {
		t.Fatal("lost changes after a failed config reload")
	}
	writePreviewFile(t, selected, `{"build":{"publish":"explicit"}}`)
	s.rebuildPending(pending)
	data, err := os.ReadFile("_site/search-index.json")
	if err != nil || len(pending) != 0 || strings.Contains(string(data), "Unmarked note") {
		t.Fatalf("reload did not apply explicit publishing: %s %v, pending %v", data, err, pending)
	}
}
