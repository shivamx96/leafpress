package content

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestScannerErrorsNameSourceFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "broken.md"), []byte("---\ntitle: [\n---\nbody"), 0644); err != nil {
		t.Fatal(err)
	}
	_, fullErr := NewScanner(root, nil).Scan()
	_, incrementalErr := ParseSingleFile(root, "broken.md")
	for _, err := range []error{fullErr, incrementalErr} {
		if err == nil || !strings.Contains(err.Error(), "broken.md") || !strings.Contains(err.Error(), "YAML") {
			t.Errorf("error must identify source and cause: %v", err)
		}
	}
}

func TestScannerPathDerivations(t *testing.T) {
	tests := []struct {
		path      string
		slug      string
		output    string
		permalink string
	}{
		{path: "index.md", slug: "", output: "index.html", permalink: "/"},
		{path: "_index.md", slug: "", output: "index.html", permalink: "/"},
		{path: "index/_index.md", slug: "index", output: filepath.Join("index", "index.html"), permalink: "/index/"},
		{path: "notes/index.md", slug: "notes/index", output: filepath.Join("notes", "index", "index.html"), permalink: "/notes/index/"},
		{path: "notes/hello.md", slug: "notes/hello", output: filepath.Join("notes", "hello", "index.html"), permalink: "/notes/hello/"},
		{path: "notes/_index.md", slug: "notes", output: filepath.Join("notes", "index.html"), permalink: "/notes/"},
		{path: "notes/migration_index.md", slug: "notes/migration_index", output: filepath.Join("notes", "migration_index", "index.html"), permalink: "/notes/migration_index/"},
		{path: "My Projects/Q&A (draft).md", slug: "My-Projects/Q-A-draft", output: filepath.Join("My-Projects", "Q-A-draft", "index.html"), permalink: "/My-Projects/Q-A-draft/"},
		{path: "My Projects/_index.md", slug: "My-Projects", output: filepath.Join("My-Projects", "index.html"), permalink: "/My-Projects/"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			slug, err := pageSlug(sourceRoute(filepath.FromSlash(tt.path)), "", filepath.Base(tt.path) == "_index.md")
			if err != nil {
				t.Fatal(err)
			}
			if slug != tt.slug {
				t.Errorf("slug = %q, want %q", slug, tt.slug)
			}
			if got := generateOutputPath(slug, filepath.Base(tt.path) == "_index.md"); got != tt.output {
				t.Errorf("output = %q, want %q", got, tt.output)
			}
			if got := generatePermalink(slug, filepath.Base(tt.path) == "_index.md"); got != tt.permalink {
				t.Errorf("permalink = %q, want %q", got, tt.permalink)
			}
		})
	}
}

func TestGenerateTitleFromUnicodeSlug(t *testing.T) {
	if got := generateTitleFromSlug("éclair-notes"); got != "Éclair Notes" {
		t.Fatalf("title = %q, want Éclair Notes", got)
	}
}

func TestParseSingleFileMergesFrontmatterAndInlineTags(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "note.md")
	markdown := "---\ntags: [Systems, notes]\n---\nBody with #systems, #LeafPress, and `#ignored`.\n"
	if err := os.WriteFile(path, []byte(markdown), 0644); err != nil {
		t.Fatal(err)
	}

	page, err := ParseSingleFile(root, "note.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Systems", "notes", "LeafPress"}
	if !reflect.DeepEqual(page.Tags, want) {
		t.Fatalf("page.Tags = %v, want %v", page.Tags, want)
	}
}

func TestScannerLeavesUntitledHomeForSiteTitle(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"index.md": "# Heading\n", "notes/_index.md": "Notes\n"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	pages, err := NewScanner(root, nil).Scan()
	if err != nil {
		t.Fatal(err)
	}
	titles := make(map[string]string)
	for _, page := range pages {
		titles[page.Slug] = page.Title
	}
	if titles[""] != "" || titles["notes"] != "Notes" {
		t.Fatalf("titles = %q; want an empty home title and a derived section title", titles)
	}
}

func TestScannerDateFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.md")
	write := func(fields string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("---\n"+fields+"\n---\nNote"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, field := range []string{"date", "created", "createdAt", "modified", "updated", "updatedAt"} {
		write(field + ": 2020-02-31")
		_, full := NewScanner(dir, nil).Scan()
		_, single := ParseSingleFile(dir, "note.md")
		for _, err := range []error{full, single} {
			if err == nil || !strings.Contains(err.Error(), "note.md: "+field+":") || !strings.Contains(err.Error(), "2020-02-31") {
				t.Errorf("%s: %v", field, err)
			}
		}
	}
	write("date: 2020-02-29\ncreated: typo")
	if _, err := ParseSingleFile(dir, "note.md"); err == nil || !strings.Contains(err.Error(), "created:") {
		t.Errorf("invalid lower-priority alias: %v", err)
	}
	write("created: 2020-02-29 10:30\ncreatedAt: 2019-01-01\nupdatedAt: 2022-03-04T11:20")
	p, err := ParseSingleFile(dir, "note.md")
	if err != nil {
		t.Fatal(err)
	}
	if p.Date.Format("2006-01-02 15:04") != "2020-02-29 10:30" || !p.Created.Equal(p.Date) || p.Modified.Format("2006-01-02 15:04") != "2022-03-04 11:20" {
		t.Errorf("dates: %v, %v, %v", p.Date, p.Created, p.Modified)
	}
	write("title: Note")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err = ParseSingleFile(dir, "note.md")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Created.Equal(info.ModTime()) || !p.Modified.IsZero() {
		t.Errorf("omitted dates: %v, %v", p.Created, p.Modified)
	}
}
