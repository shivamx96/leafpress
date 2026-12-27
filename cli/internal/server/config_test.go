package server

import (
	"net/http"
	"net/http/httptest"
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

func newPreview(t *testing.T, cfg *config.Config) (*Server, string) {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	builder := build.New(cfg, build.Options{Offline: true})
	if _, err := builder.Build(); err != nil {
		t.Fatal(err)
	}
	return New(cfg, builder, Options{}), root
}

func checkPreview(t *testing.T, handler http.Handler, path string, status int, want string) {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != status || !strings.Contains(rec.Body.String(), want) {
		t.Errorf("GET %s returned %d, want %d containing %q", path, rec.Code, status, want)
	}
}

func TestPreviewSwitchesOutputOnlyAfterSuccessfulReload(t *testing.T) {
	t.Chdir(t.TempDir())
	writePreviewFile(t, "index.md", "---\npublish: true\n---\nHome")
	writePreviewFile(t, "private.md", "Unmarked note")
	s, root := newPreview(t, config.Default())
	handler := s.handleStatic(root)
	checkPreview(t, handler, "/private/", 200, "Unmarked note")
	configPath := s.builder.ConfigPath()
	writePreviewFile(t, configPath, `{"site":{"title":"Second site"},"build":{"outputDir":"_next","publish":"explicit"}}`)
	if !s.rebuildIncremental(configPath, build.ChangeModify) {
		t.Fatal("failed to reload valid config")
	}
	checkPreview(t, handler, "/", 200, "Second site")
	checkPreview(t, handler, "/private/", 404, "")
	checkPreview(t, handler, "/search-index.json", 200, "Second site")
	// A valid config may still fail while building the new destination.
	writePreviewFile(t, "_occupied/file.txt", "Not a generated site")
	writePreviewFile(t, configPath, `{"build":{"outputDir":"_occupied"}}`)
	if s.rebuildIncremental(configPath, build.ChangeModify) {
		t.Fatal("unexpected success with an unmanaged output directory")
	}
	checkPreview(t, handler, "/", 200, "Second site")
	checkPreview(t, handler, "/private/", 404, "")
}

func TestPreviewServesBasePathAndRootLinks(t *testing.T) {
	t.Chdir(t.TempDir())
	writePreviewFile(t, "index.md", "Garden home with [[other]]")
	writePreviewFile(t, "other.md", "Other content")
	writePreviewFile(t, "repository.md", "Similar prefix")
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org/repo/"
	s, root := newPreview(t, cfg)
	handler := s.handleStatic(root)
	checkPreview(t, handler, "/repo", 200, "Garden home")
	checkPreview(t, handler, "/repo/", 200, `href="/repo/other/`)
	checkPreview(t, handler, "/repo/other/", 200, "Other content")
	checkPreview(t, handler, "/repo/style.css?v=1", 200, "body")
	checkPreview(t, handler, "/repo/search-index.json", 200, "Other content")
	checkPreview(t, handler, "/repository/", 200, "Similar prefix")
	checkPreview(t, handler, "/other/", 200, "Other content")
	checkPreview(t, handler, "/style.css", 200, "body")
	checkPreview(t, handler, "/repo/unknown/", 404, "/_lr")

	configPath := s.builder.ConfigPath()
	writePreviewFile(t, configPath, `{"site":{"baseURL":"https://example.org/my%20garden/notes"}}`)
	if !s.rebuildIncremental(configPath, build.ChangeModify) {
		t.Fatal("failed to reload base URL")
	}
	checkPreview(t, handler, "/my%20garden/notes/other/", 200, "Other content")
	checkPreview(t, handler, "/repo/other/", 404, "")
}
