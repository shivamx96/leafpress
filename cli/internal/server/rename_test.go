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
		s.watchFiles()
	}()
	defer func() {
		s.watcher.Close()
		<-done
	}()
	if err := s.addWatchDirs(root); err != nil {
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
