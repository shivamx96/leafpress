package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/shivamx96/leafpress/cli/internal/build"
	"github.com/shivamx96/leafpress/core/config"
)

func TestRenameRetriesAfterAnotherNoteIsRepaired(t *testing.T) {
	t.Chdir(t.TempDir())
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	oldPath, newPath := filepath.Join(root, "zulu.md"), filepath.Join(root, "alpha.md")
	other := filepath.Join(root, "other.md")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(oldPath, "Moving note")
	write(other, "Original")
	cfg := config.Default()
	builder := build.New(cfg, build.Options{Offline: true})
	if _, err := builder.Build(); err != nil {
		t.Fatal(err)
	}
	s := New(cfg, builder, Options{})
	write(other, "---\ntitle: [\n---\nBroken")
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	pending := map[string]build.ChangeType{oldPath: build.ChangeRename, newPath: build.ChangeCreate}
	s.rebuildPending(pending)
	if _, err := os.Stat("_site/zulu/index.html"); err != nil {
		t.Fatalf("failed rebuild lost the last good output: %v", err)
	}
	write(other, "Fixed")
	pending[other] = build.ChangeModify
	s.rebuildPending(pending)
	if _, err := os.Stat("_site/alpha/index.html"); err != nil {
		t.Fatalf("repair did not publish renamed note: %v", err)
	}
	if _, err := os.Stat("_site/zulu/index.html"); !os.IsNotExist(err) || len(pending) != 0 {
		t.Fatalf("stale path or pending events after repair: stat=%v pending=%v", err, pending)
	}
}

func TestWatcherRenamesNote(t *testing.T) {
	t.Chdir(t.TempDir())
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	oldPath, newPath := filepath.Join(root, "zulu.md"), filepath.Join(root, "alpha.md")
	if err := os.WriteFile(oldPath, []byte("Moving note"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org"
	builder := build.New(cfg, build.Options{Offline: true})
	if _, err := builder.Build(); err != nil {
		t.Fatal(err)
	}
	s := New(cfg, builder, Options{})
	s.watcher, err = fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.watchFiles(watchEvents(s.watcher))
	}()
	defer func() {
		s.watcher.Close()
		<-done
	}()
	if err := s.addWatchDirs(root, root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, oldErr := os.Stat("_site/zulu/index.html")
		_, newErr := os.Stat("_site/alpha/index.html")
		if os.IsNotExist(oldErr) && newErr == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("rename did not reach preview: old stat = %v, new stat = %v", oldErr, newErr)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, name := range []string{"graph.json", "search-index.json", "feed.xml", "sitemap.xml"} {
		data, err := os.ReadFile(filepath.Join("_site", name))
		if err != nil || strings.Contains(string(data), "/zulu/") || !strings.Contains(string(data), "/alpha/") {
			t.Errorf("stale %s after rename: %s (%v)", name, data, err)
		}
	}
}
