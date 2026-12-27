package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shivamx96/leafpress/core/config"
)

func TestBOMPublicationFlags(t *testing.T) {
	dir := newTestProject(t)
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org"
	b := New(cfg, Options{Strict: true})
	write := func(name, flag string) {
		t.Helper()
		if err := os.WriteFile(name, []byte("\uFEFF---\n"+flag+"\n---\nExcluded body"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("draft.md", "draft: true")
	write("_index.md", "publish: false")
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "hello")
	write("note.md", "publish: false")
	if _, err := b.RebuildIncremental(filepath.Join(dir, "note.md"), ChangeModify); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"index.html", "draft/index.html", "note/index.html"} {
		if _, err := os.Stat(filepath.Join("_site", path)); !os.IsNotExist(err) {
			t.Errorf("unexpected published output %s (stat error %v)", path, err)
		}
	}
	for _, path := range []string{"search-index.json", "graph.json", "feed.xml", "sitemap.xml"} {
		assertFileNotContains(t, filepath.Join("_site", path), "Excluded body", "/draft/", "/note/")
	}
}

func TestExplicitPublishingAndIncrementalWithdrawal(t *testing.T) {
	dir := newTestProject(t)
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	note := write("note.md", "---\npublish: true\n---\nPublic body\n")
	write("private.md", "Private body")
	write("_index.md", "Private home body")
	write("ignored.md", "---\npublish: true\n---\nIgnored body")
	write(".hidden.md", "---\npublish: true\n---\nHidden body")
	write("draft.md", "---\npublish: false\ndraft: true\n---\nPrivate draft")
	cfg := config.Default()
	cfg.Build.Publish = "explicit"
	cfg.Build.Ignore = []string{"ignored.md"}
	b := New(cfg, Options{IncludeDrafts: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "_site")
	assertFileContains(t, filepath.Join(out, "note", "index.html"), "Public body")
	if body, err := os.ReadFile(filepath.Join(out, "index.html")); err == nil {
		if strings.Contains(string(body), "Private home body") {
			t.Fatal("private home content published")
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, name := range []string{"private", "draft", "ignored", ".hidden"} {
		if _, err := os.Stat(filepath.Join(out, name, "index.html")); !os.IsNotExist(err) {
			t.Fatalf("private output %s exists: %v", name, err)
		}
	}
	write("note.md", "Withdrawn body")
	if _, err := b.RebuildIncremental(note, ChangeModify); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "note", "index.html")); !os.IsNotExist(err) {
		t.Fatalf("withdrawn output exists: %v", err)
	}
	assertFileNotContains(t, filepath.Join(out, "search-index.json"), `"/note/"`)
	write("note.md", "---\npublish: true\n---\nRestored body")
	if _, err := b.RebuildIncremental(note, ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, filepath.Join(out, "note", "index.html"), "Restored body")
}

func TestNativePaddedFrontmatterPublication(t *testing.T) {
	for _, mode := range []string{"all", "explicit"} {
		t.Run(mode, func(t *testing.T) {
			dir := newTestProject(t)
			cfg := config.Default()
			cfg.Build.Publish = mode
			cfg.Site.BaseURL = "https://example.org"
			b := New(cfg, Options{Strict: true, Offline: true})
			write := func(name, fields string) {
				t.Helper()
				body := "\uFEFF--- \t\r\n" + fields + "\r\n---\t\r\nMarker for " + name
				if err := os.WriteFile(name+".md", []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			checkExcluded := func(name string) {
				t.Helper()
				if _, err := os.Stat(filepath.Join("_site", name, "index.html")); !os.IsNotExist(err) {
					t.Errorf("unexpected output for %s: %v", name, err)
				}
				for _, file := range []string{"index.html", "search-index.json", "graph.json", "feed.xml", "sitemap.xml"} {
					assertFileNotContains(t, filepath.Join("_site", file), "/"+name+"/", "Marker for "+name)
				}
			}
			write("draft", "publish: true\r\ndraft: true")
			write("hidden", "publish: false")
			write("_index", "publish: true")
			write("keep", "publish: true")
			write("note", "publish: true")
			if _, err := b.Build(); err != nil {
				t.Fatal(err)
			}
			checkExcluded("draft")
			checkExcluded("hidden")
			assertFileContains(t, "_site/note/index.html", "Marker for note")
			write("note", "publish: false")
			if _, err := b.RebuildIncremental(filepath.Join(dir, "note.md"), ChangeModify); err != nil {
				t.Fatal(err)
			}
			checkExcluded("note")
			assertFileContains(t, "_site/keep/index.html", "Marker for keep")
		})
	}
}

func TestNativeMisplacedPublicationFlags(t *testing.T) {
	dir := newTestProject(t)
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org"
	b := New(cfg, Options{Strict: true, Offline: true})
	file := filepath.Join(dir, "hidden.md")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s+"\nPrivate text"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("---\ndraft: true\n---")
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{
		"draft: true\n---", "publish: false\n---",
		"title: Weekly: review\ndraft: true\n---",
		"description: |\n  ```\n  x\n  ```\ntitle: a: b\ndraft: true\n---",
		"title: @home plan\npublish: false\n---",
		"draft: true\n",
		"draft: true\ndraft: false\n---",
		"title: [broken\n\"publish\": false\n---",
	} {
		write("\n---\n" + flag)
		_, incrementalErr := b.RebuildIncremental(file, ChangeModify)
		_, fullErr := b.Build()
		for _, err := range []error{incrementalErr, fullErr} {
			if err == nil || !strings.Contains(err.Error(), "hidden.md") || !strings.Contains(err.Error(), "line 2") {
				t.Fatalf("expected filename and line for %s, got %v", flag, err)
			}
		}
		if _, err := os.Stat("_site/hidden/index.html"); !os.IsNotExist(err) {
			t.Fatalf("misplaced block created a page: %v", err)
		}
		for _, path := range []string{"search-index.json", "graph.json", "feed.xml", "sitemap.xml"} {
			assertFileNotContains(t, filepath.Join("_site", path), "/hidden/", "Private text")
		}
		assertFileContains(t, "_site/note/index.html", "hello")
	}
}
