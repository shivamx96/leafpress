package build

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shivamx96/leafpress/core/config"
)

func TestIncrementalConfigDirectoryAlias(t *testing.T) {
	dir := newTestProject(t)
	alias := filepath.Join(t.TempDir(), "garden-link")
	if err := os.Symlink(dir, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	real := filepath.Join(dir, "preview.json")
	if err := os.WriteFile(real, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	b := New(config.Default(), Options{ConfigPath: filepath.Join(alias, "preview.json"), Offline: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(real); err != nil {
		t.Fatal(err)
	}
	if !b.IsConfigPath(real) || b.IsConfigPath(filepath.Join(t.TempDir(), "preview.json")) {
		t.Fatal("config removal must match the selected directory only")
	}
	if err := os.WriteFile(real, []byte(`{"build":{"publish":"explicit"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	stats, err := b.RebuildIncremental(real, ChangeCreate)
	if err != nil || !stats.FullRebuild {
		t.Fatalf("reload via directory alias = %+v, %v", stats, err)
	}
	if _, err := os.Stat("_site/note/index.html"); !os.IsNotExist(err) {
		t.Fatalf("unmarked note still visible: %v", err)
	}
}

func TestIncrementalConfigNameCase(t *testing.T) {
	dir := newTestProject(t)
	actual := filepath.Join(dir, "preview.json")
	selected := filepath.Join(dir, "Preview.json")
	if err := os.WriteFile(actual, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := os.Stat(selected)
	caseInsensitive := err == nil
	if !caseInsensitive {
		if err := os.WriteFile(selected, []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	b := New(config.Default(), Options{ConfigPath: selected, Offline: true})
	if err := os.Remove(actual); err != nil {
		t.Fatal(err)
	}
	if b.IsConfigPath(actual) != caseInsensitive {
		t.Fatalf("wrong match for removed entry on case-insensitive=%v filesystem", caseInsensitive)
	}
}
