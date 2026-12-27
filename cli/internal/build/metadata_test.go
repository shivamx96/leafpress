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
