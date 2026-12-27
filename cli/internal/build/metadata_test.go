package build

import (
	"os"
	"strings"
	"testing"

	"github.com/shivamx96/leafpress/core/config"
)

func TestNativeBaseURLTrailingSlash(t *testing.T) {
	newTestProject(t)
	if err := os.WriteFile("note.md", []byte("---\nimage: /page.png\ntags: [go]\n---\n[Link](/original)"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org/repo/"
	cfg.Site.Image = "/fallback.png"
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(cfg.Site.BaseURL, "/")
	assertFileContains(t, "_site/note/index.html", `rel="canonical" href="`+base+`/note/"`, `property="og:url" content="`+base+`/note/"`, `property="og:image" content="`+base+`/page.png"`, `href="/original"`)
	assertFileContains(t, "_site/tags/go/index.html", `rel="canonical" href="`+base+`/tags/go/"`, `name="twitter:image" content="`+base+`/fallback.png"`)
	for _, name := range []string{"feed.xml", "sitemap.xml"} {
		assertFileContains(t, "_site/"+name, base+"/note/")
	}
}

func TestNativeAbsolutePageImage(t *testing.T) {
	newTestProject(t)
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org/repo/"
	cfg.Site.Image = "/fallback.png"
	if err := os.WriteFile("note.md", []byte("---\nimage: https://cdn.example.org/cover.jpg?w=800&v=2\n---\nNote"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	const image = `content="https://cdn.example.org/cover.jpg?w=800&amp;v=2"`
	assertFileContains(t, "_site/note/index.html", `property="og:image" `+image, `name="twitter:image" `+image)
}

func TestNativeInvalidMetadata(t *testing.T) {
	for _, tc := range []struct{ file, field, value string }{
		{"note.md", "image", "//cdn.example.org/cover.jpg"},
		{"note.md", "image", "ftp://cdn.example.org/cover.jpg"},
		{"note.md", "date", "2020-02-31"},
		{"note.md", "created", "someday"},
		{"note.md", "createdAt", "someday"},
		{"note.md", "modified", "someday"},
		{"note.md", "updated", "someday"},
		{"note.md", "updatedAt", "someday"},
		{"note.md", "readingTime", "0"},
		{"note.md", "readingTime", "-1"},
		{"note.md", "readingTime", "1.5"},
		{"_index.md", "sort", "popularity"},
	} {
		t.Run(tc.field+"="+tc.value, func(t *testing.T) {
			newTestProject(t)
			if err := os.WriteFile(tc.file, []byte("---\n"+tc.field+": "+tc.value+"\n---\nNote"), 0644); err != nil {
				t.Fatal(err)
			}
			_, err := New(config.Default(), Options{Strict: true}).Build()
			if err == nil || !strings.Contains(err.Error(), tc.file) || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("want file and field in error, got %v", err)
			}
		})
	}
}
