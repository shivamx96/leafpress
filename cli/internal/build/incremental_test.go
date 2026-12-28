package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shivamx96/leafpress/core/assets"
	"github.com/shivamx96/leafpress/core/config"
)

func TestIncrementalMarkdownRefreshesDependentPagesAndArtifacts(t *testing.T) {
	dir := newTestProject(t)
	sourcePath := filepath.Join(dir, "note.md")
	targetPath := filepath.Join(dir, "target.md")
	if err := os.WriteFile(sourcePath, []byte(`---
title: Old Title
date: 2026-01-01
tags: [shared]
---

Links to [[Target]].
`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetPath, []byte("# Target\n\nTarget body.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.com"
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	targetOutput := filepath.Join(dir, "_site", "target", "index.html")
	assertFileContains(t, targetOutput, `class="lp-backlink" href="/note/">Old Title</a>`)

	if err := os.WriteFile(sourcePath, []byte(`---
title: New Title
date: 2026-01-01
modified: 2026-02-03
tags: [shared]
---

The link is gone.

`+"```mermaid\ngraph TD\nA --> B\n```\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(sourcePath, ChangeModify); err != nil {
		t.Fatal(err)
	}

	assertFileContains(t, targetOutput, ">New Title</a>") // automatic navigation
	assertFileNotContains(t, targetOutput, `class="lp-backlink"`)
	assertFileContains(t, filepath.Join(dir, "_site", "tags", "shared", "index.html"), ">New Title<")
	assertFileNotContains(t, filepath.Join(dir, "_site", "tags", "shared", "index.html"), ">Old Title<")
	assertFileContains(t, filepath.Join(dir, "_site", "feed.xml"), "<title>New Title</title>")
	assertFileNotContains(t, filepath.Join(dir, "_site", "feed.xml"), "<title>Old Title</title>")
	assertFileContains(t, filepath.Join(dir, "_site", "tags", "shared", "feed.xml"), "<title>New Title</title>")
	assertFileNotContains(t, filepath.Join(dir, "_site", "tags", "shared", "feed.xml"), "<title>Old Title</title>")
	assertFileContains(t, filepath.Join(dir, "_site", "sitemap.xml"), "<lastmod>2026-02-03</lastmod>")
	if _, err := os.Stat(filepath.Join(dir, "_site", filepath.FromSlash(assets.BuiltinMermaidJS))); err != nil {
		t.Fatalf("incremental rebuild did not materialize Mermaid: %v", err)
	}

	if err := os.WriteFile(sourcePath, []byte("# New Title\n\nNo diagram now.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(sourcePath, ChangeModify); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "_site", filepath.FromSlash(assets.BuiltinMermaidJS))); !os.IsNotExist(err) {
		t.Fatalf("unused Mermaid asset remains after incremental rebuild: %v", err)
	}
}

func TestIncrementalMarkdownDeletionRefreshesGlobalState(t *testing.T) {
	dir := newTestProject(t)
	sourcePath := filepath.Join(dir, "note.md")
	targetPath := filepath.Join(dir, "target.md")
	if err := os.WriteFile(sourcePath, []byte(`---
title: Source
date: 2026-01-01
tags: [only-tag]
---

[[Target]]

`+"```mermaid\ngraph TD\nA --> B\n```\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetPath, []byte("# Target\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.com"
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(sourcePath); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(sourcePath, ChangeDelete); err != nil {
		t.Fatal(err)
	}

	targetOutput := filepath.Join(dir, "_site", "target", "index.html")
	assertFileNotContains(t, targetOutput, "Source", `class="lp-backlink"`)
	assertFileNotContains(t, filepath.Join(dir, "_site", "feed.xml"), "<title>Source</title>")
	assertFileNotContains(t, filepath.Join(dir, "_site", "sitemap.xml"), "https://example.com/note/")
	if _, err := os.Stat(filepath.Join(dir, "_site", "tags")); !os.IsNotExist(err) {
		t.Fatalf("empty tags output remains after deletion: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "_site", filepath.FromSlash(assets.BuiltinMermaidJS))); !os.IsNotExist(err) {
		t.Fatalf("unused Mermaid asset remains after deletion: %v", err)
	}
}

func TestIncrementalRejectsRouteCollisionBeforeChangingState(t *testing.T) {
	dir := newTestProject(t)
	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	published := filepath.Join(dir, "_site", "note", "index.html")
	before, err := os.ReadFile(published)
	if err != nil {
		t.Fatal(err)
	}

	childPath := filepath.Join(dir, "note", "child.md")
	if err := os.MkdirAll(filepath.Dir(childPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(childPath, []byte("# Child\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(childPath, ChangeCreate); err == nil || !strings.Contains(err.Error(), `output route "/note/"`) {
		t.Fatalf("RebuildIncremental error = %v, want route collision", err)
	}
	if b.pagesByPath[filepath.Join("note", "child.md")] != nil {
		t.Fatal("rejected page was added to the builder cache")
	}
	after, err := os.ReadFile(published)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("rejected incremental build changed published output")
	}
}

func TestIncrementalSectionListingsTrackAddsAndDeletes(t *testing.T) {
	dir := newTestProject(t)
	sectionDir := filepath.Join(dir, "field-notes")
	if err := os.MkdirAll(sectionDir, 0755); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(sectionDir, "_index.md")
	onePath := filepath.Join(sectionDir, "one.md")
	if err := os.WriteFile(indexPath, []byte("# Field Notes\n\nManual introduction.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(onePath, []byte("# One\n\nFirst note.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	twoPath := filepath.Join(sectionDir, "two.md")
	if err := os.WriteFile(twoPath, []byte("# Two\n\nSecond note.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(twoPath, ChangeCreate); err != nil {
		t.Fatal(err)
	}

	outputIndex := filepath.Join(dir, "_site", "field-notes", "index.html")
	assertFileContains(t, outputIndex, "Manual introduction.", ">Two<", ">One<")

	if err := os.Remove(onePath); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(onePath, ChangeDelete); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, outputIndex, "Manual introduction.", ">Two<")
	data, err := os.ReadFile(outputIndex)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), ">One<") {
		t.Fatal("deleted page remains in the hand-authored section listing")
	}

	// Removing the manual index should replace it with an auto-index rather
	// than deleting the section listing while pages remain.
	if err := os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(indexPath, ChangeDelete); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, outputIndex, ">Two<")
	data, err = os.ReadFile(outputIndex)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "Manual introduction.") {
		t.Fatal("deleted manual index content remains in the auto-index")
	}
}

func TestIncrementalStaticDeletionRemovesOutput(t *testing.T) {
	dir := newTestProject(t)
	staticDir := filepath.Join(dir, "static", "images")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(staticDir, "logo.txt")
	if err := os.WriteFile(source, []byte("logo"), 0644); err != nil {
		t.Fatal(err)
	}

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "_site", "static", "images", "logo.txt")
	if _, err := os.Stat(output); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(source, ChangeDelete); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("deleted static output still exists: %v", err)
	}
}

func TestIncrementalInlineTagChangesRebuildTagPages(t *testing.T) {
	dir := newTestProject(t)
	notePath := filepath.Join(dir, "note.md")
	// Unrelated listings should only be rebuilt if the navigation changes.
	if err := os.WriteFile("other.md", []byte("# Other\n\n#unrelated"), 0644); err != nil {
		t.Fatal(err)
	}
	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(notePath, []byte("# Note\n\nNow tracking #alpha.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	stats, err := b.RebuildIncremental(notePath, ChangeModify)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TagsRebuilt != 1 {
		t.Fatalf("TagsRebuilt = %d, want 1", stats.TagsRebuilt)
	}
	alphaPage := filepath.Join(dir, "_site", "tags", "alpha", "index.html")
	assertFileContains(t, alphaPage, ">Note<")

	if err := os.WriteFile(notePath, []byte("# Note\n\nNow tracking #beta.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	stats, err = b.RebuildIncremental(notePath, ChangeModify)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TagsRebuilt != 2 {
		t.Fatalf("TagsRebuilt = %d, want 2", stats.TagsRebuilt)
	}
	if _, err := os.Stat(alphaPage); !os.IsNotExist(err) {
		t.Fatalf("removed inline tag page still exists: %v", err)
	}
	assertFileContains(t, filepath.Join(dir, "_site", "tags", "beta", "index.html"), ">Note<")

	// Changing both the title and the tag must also create the new listing
	// and remove the old one while refreshing the unrelated listing.
	if err := os.WriteFile(notePath, []byte("---\ntitle: Renamed\n---\nNow tracking #gamma.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	stats, err = b.RebuildIncremental(notePath, ChangeModify)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TagsRebuilt != 3 {
		t.Fatalf("TagsRebuilt = %d, want 3", stats.TagsRebuilt)
	}
	if _, err := os.Stat("_site/tags/beta"); !os.IsNotExist(err) {
		t.Fatalf("removed tag still exists after rename: %v", err)
	}
	assertFileContains(t, "_site/tags/gamma/index.html", ">Renamed<")
	assertFileContains(t, "_site/tags/unrelated/index.html", ">Renamed</a>")
}

func TestFailedConfigRebuildRestoresPreviousBuilderState(t *testing.T) {
	dir := newTestProject(t)
	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("first Build: %v", err)
	}

	oldCfg := b.cfg
	oldOutputDir := b.outputDir
	oldTemplates := b.templates
	pagePath := filepath.Join(dir, "_site", "note", "index.html")
	published, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "leafpress.json")
	if err := os.WriteFile(configPath, []byte(`{"site":{"title":"Updated"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "static", "leafpress"), 0755); err != nil {
		t.Fatal(err)
	}

	if _, err := b.RebuildIncremental(configPath, ChangeModify); err == nil {
		t.Fatal("config rebuild should fail during static generation")
	}
	if b.cfg != oldCfg || b.outputDir != oldOutputDir || b.templates != oldTemplates {
		t.Error("failed config rebuild did not restore the previous builder configuration")
	}
	got, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(published) {
		t.Error("failed config rebuild replaced the published output")
	}
	assertNoOutputTransactions(t, dir, "_site")
}

func assertFileContains(t *testing.T, path string, wants ...string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range wants {
		if !strings.Contains(string(data), want) {
			t.Errorf("%s does not contain %q", path, want)
		}
	}
}

func assertFileNotContains(t *testing.T, path string, unwanted ...string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range unwanted {
		if strings.Contains(string(data), value) {
			t.Errorf("%s unexpectedly contains %q", path, value)
		}
	}
}

func TestFilenamesWithSpacesPublishCleanURLsAndFollowFrontmatterSlug(t *testing.T) {
	dir := newTestProject(t)
	notePath := filepath.Join(dir, "My Note.md")
	if err := os.WriteFile(notePath, []byte("Body.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("See [[My Note]] and [[Q&A]].\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Q&A.md"), []byte("Answers.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(dir, "_site")
	assertFileContains(t, filepath.Join(site, "My-Note", "index.html"), ">My Note<")
	assertFileContains(t, filepath.Join(site, "Q-A", "index.html"), ">Q&amp;A<")
	assertFileContains(t, filepath.Join(site, "note", "index.html"), `href="/My-Note/">My Note</a>`, `href="/Q-A/">Q&amp;A</a>`)

	// The preview server applies a frontmatter slug and removes the old URL.
	if err := os.WriteFile(notePath, []byte("---\nslug: first-note\n---\nBody.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(notePath, ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, filepath.Join(site, "first-note", "index.html"), ">My Note<")
	assertFileContains(t, filepath.Join(site, "note", "index.html"), `href="/first-note/">My Note</a>`)
	if _, err := os.Stat(filepath.Join(site, "My-Note")); !os.IsNotExist(err) {
		t.Fatalf("old URL remains after the frontmatter slug changed: %v", err)
	}
}

func TestUntitledHomeUsesSiteTitle(t *testing.T) {
	dir := newTestProject(t)
	homePath := filepath.Join(dir, "index.md")
	if err := os.WriteFile(homePath, []byte("# Welcome\n\nHome body.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Site.Title = "Q&A Garden"
	cfg.Features.Graph = true
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(dir, "_site")
	home := filepath.Join(site, "index.html")
	assertFileContains(t, home, `<h1 class="lp-title">Q&amp;A Garden</h1>`, `og:title" content="Q&amp;A Garden"`)
	assertFileNotContains(t, home, `<h1 class="lp-title">.</h1>`)
	assertFileContains(t, filepath.Join(site, "search-index.json"), `"title": "Q\u0026A Garden"`)
	assertFileContains(t, filepath.Join(site, "graph.json"), `"title": "Q\u0026A Garden"`)

	// Preview rebuilds apply the same fallback, and a frontmatter title wins.
	if err := os.WriteFile(homePath, []byte("# Welcome\n\nEdited body.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(homePath, ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, home, `<h1 class="lp-title">Q&amp;A Garden</h1>`, "Edited body.")
	if err := os.WriteFile(homePath, []byte("---\ntitle: Front Door\n---\nBody.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(homePath, ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, home, `<h1 class="lp-title">Front Door</h1>`)
}

func TestGeneratedSectionTitlesKeepFolderNames(t *testing.T) {
	dir := newTestProject(t)
	for name, body := range map[string]string{
		"Q&A/first.md":        "First answer.\n",
		"field-notes/rain.md": "Rain.\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(dir, "_site")
	qa := filepath.Join(site, "Q-A", "index.html")
	notes := filepath.Join(site, "field-notes", "index.html")
	assertFileContains(t, qa, `<h1 class="lp-section-title">Q&amp;A</h1>`)
	assertFileContains(t, notes, `<h1 class="lp-section-title">Field Notes</h1>`)
	assertFileContains(t, filepath.Join(site, "note", "index.html"), `href="/Q-A/"`, `>Q&amp;A</a>`)

	// Preview rebuilds regenerate the same titles.
	for _, name := range []string{"Q&A/first.md", "field-notes/rain.md"} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte("Edited.\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := b.RebuildIncremental(path, ChangeModify); err != nil {
			t.Fatal(err)
		}
	}
	assertFileContains(t, qa, `<h1 class="lp-section-title">Q&amp;A</h1>`)
	assertFileContains(t, notes, `<h1 class="lp-section-title">Field Notes</h1>`)
}

func TestIncrementalReloadUsesSelectedConfig(t *testing.T) {
	dir := newTestProject(t)
	selected := filepath.Join(dir, "preview.json")
	if err := os.WriteFile("index.md", []byte("---\npublish: true\n---\nHome"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Build.Publish = "explicit"
	b := New(cfg, Options{ConfigPath: "preview.json", Offline: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"leafpress.json", "other/preview.json"} {
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(`{"build":{"publish":"all"}}`), 0644); err != nil {
			t.Fatal(err)
		}
		stats, err := b.RebuildIncremental(filepath.Join(dir, name), ChangeModify)
		if err != nil || stats.FullRebuild {
			t.Fatalf("unrelated config %q triggered a rebuild: %+v, %v", name, stats, err)
		}
	}

	if _, err := b.RebuildIncremental(selected, ChangeDelete); err == nil {
		t.Fatal("missing config silently fell back to defaults")
	}
	if _, err := os.Stat("_site/note/index.html"); !os.IsNotExist(err) {
		t.Fatalf("unmarked note appeared after a config edit: %v", err)
	}
	if err := os.WriteFile(selected, []byte(`{"site":{"title":"Changed"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	stats, err := b.RebuildIncremental(selected, ChangeCreate)
	if err != nil || !stats.FullRebuild {
		t.Fatalf("reload = %+v, %v", stats, err)
	}
	assertFileContains(t, "_site/note/index.html", "Changed")
}

func TestIncrementalWarningsTrackLinksAfterEditAndDelete(t *testing.T) {
	dir := newTestProject(t)
	source := filepath.Join(dir, "note.md")
	target := filepath.Join(dir, "target.md")
	if err := os.WriteFile(target, []byte("# Target"), 0644); err != nil {
		t.Fatal(err)
	}
	b := New(config.Default(), Options{Offline: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	check := func(path string, change ChangeType, want int) {
		t.Helper()
		stats, err := b.RebuildIncremental(path, change)
		if err != nil {
			t.Fatal(err)
		}
		if stats.WarningCount != want {
			t.Fatalf("%s: got %d warnings, want %d", path, stats.WarningCount, want)
		}
	}
	if err := os.WriteFile(source, []byte("# Note\n\n[[target]] and [[missing]]"), 0644); err != nil {
		t.Fatal(err)
	}
	check(source, ChangeModify, 1)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	check(target, ChangeDelete, 2)
	check(target, ChangeRename, 2)
	if err := os.WriteFile(b.ConfigPath(), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	check(b.ConfigPath(), ChangeModify, 2)
	if err := os.WriteFile(source, []byte("# Note\n\nNo links"), 0644); err != nil {
		t.Fatal(err)
	}
	check(source, ChangeModify, 0)
}

func TestNativeCanonicalSlugCollisionPreservesPublishedSite(t *testing.T) {
	newTestProject(t)
	const slug = "e\u0301clair"
	if err := os.WriteFile("first.md", []byte("---\nslug: "+slug+"\n---\nOriginal"), 0644); err != nil {
		t.Fatal(err)
	}
	b := New(config.Default(), Options{Offline: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	search := "_site/search-index.json"
	assertFileContains(t, search, "/"+slug+"/")
	published := filepath.Join("_site", slug, "index.html")
	if err := os.WriteFile("second.md", []byte("---\nslug: \u00e9clair\n---\nDuplicate"), 0644); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "first.md") || !strings.Contains(err.Error(), "second.md") {
			t.Fatalf("expected a route error naming both notes, got %v", err)
		}
		assertFileContains(t, published, "Original")
		assertFileNotContains(t, published, "Duplicate")
		assertFileContains(t, search, "/"+slug+"/")
		assertFileNotContains(t, search, "Duplicate", "/\u00e9clair/")
		if b.pagesByPath["second.md"] != nil {
			t.Fatal("failed build changed the page cache")
		}
	}
	_, err := b.RebuildIncremental("second.md", ChangeCreate)
	check(err)
	_, err = b.Build()
	check(err)
}

func TestNativeCanonicalWikiLinkAndBacklink(t *testing.T) {
	newTestProject(t)
	const slug = "cafe\u0301"
	if err := os.WriteFile("target.md", []byte("---\nslug: "+slug+"\n---\nCoffee"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Features.Graph = true
	b := New(cfg, Options{Offline: true, Strict: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("note.md", []byte("See [[Café|Coffee]]."), 0644); err != nil {
		t.Fatal(err)
	}
	stats, err := b.RebuildIncremental("note.md", ChangeModify)
	if err != nil || stats.WarningCount != 0 {
		t.Fatalf("rebuild = %+v, %v", stats, err)
	}
	check := func() {
		t.Helper()
		assertFileContains(t, "_site/note/index.html", `class="lp-wikilink" href="/`+slug+`/">Coffee</a>`)
		assertFileContains(t, filepath.Join("_site", slug, "index.html"), `class="lp-backlink" href="/note/"`)
		assertFileContains(t, "_site/graph.json", `"target": "`+slug+`"`)
	}
	check()
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestSectionReferencesRefreshInPreview(t *testing.T) {
	dir := newTestProject(t)
	if err := os.Mkdir("notes", 0755); err != nil {
		t.Fatal(err)
	}
	write := func(file, body string) string {
		t.Helper()
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	const section = "notes/_index.md"
	const source = "note.md"
	const listing = "_site/notes/index.html"
	const note = "_site/note/index.html"
	write(section, "Intro **one**.")
	write(source, "See [[notes]].")
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org/base"
	b := New(cfg, Options{Strict: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, listing, `data-current-slug="notes"`, `class="lp-backlink" href="/base/note/"`)
	assertFileContains(t, note, `data-lp-section-url="/base/notes/"`, `data-description="Intro one."`)
	assertFileNotContains(t, "_site/search-index.json", `"url": "/base/notes/"`)
	if _, err := b.RebuildIncremental(write(section, "Intro two."), ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, note, `data-description="Intro two."`)
	if _, err := b.RebuildIncremental(write(source, "No reference."), ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileNotContains(t, listing, `class="lp-backlink"`)
	assertFileNotContains(t, note, `data-lp-section-url=`)
	if _, err := b.RebuildIncremental(write(section, "Now see [[note]]."), ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, note, `class="lp-backlink" href="/base/notes/"`, `data-lp-section-url="/base/notes/"`)
}

func TestIncrementalNavigationOnGeneratedPages(t *testing.T) {
	for _, mode := range []string{config.NavAutomatic, config.NavExplicit} {
		t.Run(mode, func(t *testing.T) {
			dir := newTestProject(t)
			// None of the edited pages belong to either tag.
			if err := os.WriteFile("tagged.md", []byte("---\ntags: [books, music]\n---\n# Shelf"), 0644); err != nil {
				t.Fatal(err)
			}
			cfg := config.Default()
			cfg.Navigation.Mode = mode
			if mode == config.NavExplicit {
				cfg.Navigation.Items = []config.NavItem{{Label: "Fixed", Path: "/note/"}}
			}
			b := New(cfg, Options{})
			if _, err := b.Build(); err != nil {
				t.Fatal(err)
			}
			check := func(path, body string, change ChangeType, visible, absent string) {
				t.Helper()
				src := filepath.Join(dir, path)
				if change == ChangeDelete {
					if err := os.Remove(src); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.MkdirAll(filepath.Dir(src), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(src, []byte(body), 0644); err != nil {
						t.Fatal(err)
					}
				}
				stats, err := b.RebuildIncremental(src, change)
				if err != nil {
					t.Fatal(err)
				}
				if stats.FullRebuild {
					t.Fatal("unexpected full rebuild")
				}
				if mode == config.NavExplicit && stats.TagsRebuilt != 0 {
					t.Errorf("unchanged explicit navigation rebuilt %d unrelated tags", stats.TagsRebuilt)
				}
				for _, output := range []string{
					"_site/404.html", "_site/tags/index.html",
					"_site/tags/books/index.html", "_site/tags/music/index.html",
				} {
					if mode == config.NavExplicit {
						assertFileContains(t, output, ">Fixed</a>")
						assertFileNotContains(t, output, "/sample/", "/topics/")
						continue
					}
					if visible != "" {
						assertFileContains(t, output, visible)
					}
					if absent != "" {
						assertFileNotContains(t, output, absent)
					}
				}
			}
			const note = "---\ntitle: Sample Title\n---\nBody"
			check("note.md", "---\ndraft: true\n---\n", ChangeModify, "", "/note/")
			check("sample.md", note, ChangeCreate, "Sample Title", "")
			check("sample.md", "---\ndraft: true\n---\n", ChangeModify, "", "/sample/")
			check("sample.md", note, ChangeModify, "Sample Title", "")
			check("sample.md", "---\npublish: false\n---\n", ChangeModify, "", "Sample Title")
			check("sample.md", note, ChangeModify, "/sample/", "")
			check("sample.md", "", ChangeDelete, "", "/sample/")
			check("topics/_index.md", "---\ntitle: Old Section\n---\n", ChangeCreate, "Old Section", "")
			check("topics/_index.md", "---\ntitle: New Section\n---\n", ChangeModify, "New Section", "Old Section")
			check("topics/_index.md", "", ChangeDelete, "", "New Section")
		})
	}
}

func TestSubscriptInFullAndIncrementalBuilds(t *testing.T) {
	dir := newTestProject(t)
	path := filepath.Join(dir, "note.md")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("H~2~O ~~old~~")
	cfg := config.Default()
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "H<del>2</del>O <del>old</del>")
	cfg.Features.Subscript = true
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "H<sub>2</sub>O <del>old</del>")
	write("CO~2~")
	if _, err := b.RebuildIncremental(path, ChangeModify); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "CO<sub>2</sub>", `name="description" content="CO2"`)
	assertFileContains(t, "_site/search-index.json", "CO2")
}

func TestIncrementalHeadingLinkTracksRenamesAndRepairs(t *testing.T) {
	newTestProject(t)
	if err := os.WriteFile("note.md", []byte("## Local\n\n[[#Local|here]] and [[target#What's new|go]]"), 0644); err != nil {
		t.Fatal(err)
	}
	writeTarget := func(heading string) {
		t.Helper()
		if err := os.WriteFile("target.md", []byte("---\ntitle: Target\n---\n## "+heading), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writeTarget("What's new")
	cfg := config.Default()
	cfg.Features.Graph = true
	cfg.Site.BaseURL = "https://example.org/garden/"
	b := New(cfg, Options{Offline: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	const source = "_site/note/index.html"
	const target = "_site/target/index.html"
	const graph = "_site/graph.json"
	check := func() {
		t.Helper()
		assertFileContains(t, source, `href="#local">here</a>`, `href="/garden/target/#whats-new">go</a>`)
		assertFileNotContains(t, source, `class="lp-backlink"`, `class="lp-broken-link"`)
		assertFileContains(t, target, `class="lp-backlink" href="/garden/note/"`)
		assertFileContains(t, graph, `"target": "target"`)
		assertFileNotContains(t, graph, `"target": "note"`)
	}
	check()
	edit := func(heading string, warnings int) {
		t.Helper()
		writeTarget(heading)
		stats, err := b.RebuildIncremental("target.md", ChangeModify)
		if err != nil || stats.WarningCount != warnings {
			t.Fatalf("edit heading to %q = %+v, %v, want %d warnings", heading, stats, err, warnings)
		}
	}
	edit("Renamed", 1)
	assertFileContains(t, source, `<span class="lp-broken-link">go</span>`)
	assertFileNotContains(t, target, `class="lp-backlink"`)
	assertFileNotContains(t, graph, `"target": "target"`)
	if _, err := New(cfg, Options{Strict: true, Offline: true}).Build(); err == nil || !strings.Contains(err.Error(), "strict build failed with 1 warning") {
		t.Fatalf("strict build with a missing heading = %v", err)
	}
	edit("What's new", 0)
	check()
}

func TestIncrementalRestoresScanOrder(t *testing.T) {
	newTestProject(t)
	if err := os.Mkdir("books", 0755); err != nil {
		t.Fatal(err)
	}
	// WalkDir visits books/a.md before books-extra.md. Sorting whole paths
	// or published slugs instead of path components would reverse them.
	const note = "---\ndate: 2026-01-01\n---\nShared search term. [[note]]"
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"a.md", "books/a.md", "books/z.md", "books-extra.md", "z.md"} {
		write(name, note)
	}
	b := New(config.Default(), Options{Offline: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("_site", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	want := make(map[string]string)
	for _, name := range []string{"search-index.json", "graph.json", "note/index.html", "books/index.html", "404.html"} {
		want[name] = read(name)
	}
	rebuild := func(name string, change ChangeType) {
		t.Helper()
		stats, err := b.RebuildIncremental(name, change)
		if err != nil || stats.FullRebuild {
			t.Fatalf("rebuilding %s: %+v, %v", name, stats, err)
		}
	}
	for _, name := range []string{"a.md", "books/a.md", "books/z.md"} {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		rebuild(name, ChangeDelete)
		write(name, note)
		rebuild(name, ChangeCreate)
		for path, original := range want {
			if read(path) != original {
				t.Errorf("%s differs from full build after recreating %s", path, name)
			}
		}
	}
	write("a.md", "---\ndraft: true\n---\n")
	rebuild("a.md", ChangeModify)
	write("a.md", note)
	rebuild("a.md", ChangeModify)
	if read("search-index.json") != want["search-index.json"] {
		t.Error("restoring a draft moved it in the search index")
	}
}
