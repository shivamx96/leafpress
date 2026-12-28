package build

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shivamx96/leafpress/core/assets"
	"github.com/shivamx96/leafpress/core/config"
)

func readClientScript(t *testing.T, siteDir string) (string, string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(siteDir, "static", "leafpress", "app.*.js"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("client script files = %v, err = %v; want exactly one", matches, err)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	rel := filepath.ToSlash(strings.TrimPrefix(matches[0], siteDir+string(filepath.Separator)))
	want := "static/leafpress/app." + assets.Sum(data)[:32] + ".js"
	if rel != want {
		t.Fatalf("client script path = %q, want content-addressed path %q", rel, want)
	}
	return rel, string(data)
}

func TestNoFeedDiscoveryWithoutOrigin(t *testing.T) {
	dir := newTestProject(t)
	if err := os.Mkdir(filepath.Join(dir, "posts"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "posts/hello.md"), []byte("---\ntags: [meta]\n---\nHello"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"note/index.html", "posts/index.html", "posts/hello/index.html", "tags/meta/index.html", "404.html"} {
		assertFileNotContains(t, filepath.Join(dir, "_site", path), "feed.xml", `class="lp-rss-link"`)
	}
	if _, err := os.Stat(filepath.Join(dir, "_site/feed.xml")); !os.IsNotExist(err) {
		t.Errorf("expected no feed without a base URL, got %v", err)
	}
}

func TestBuildSharesOneContentAddressedClientScript(t *testing.T) {
	dir := newTestProject(t)
	if err := os.WriteFile(filepath.Join(dir, "other.md"), []byte("# Other\n\nhello\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}

	siteDir := filepath.Join(dir, "_site")
	clientPath, client := readClientScript(t, siteDir)
	scriptTag := `<script src="/` + clientPath + `" defer></script>`
	for _, rel := range []string{"note/index.html", "other/index.html", "404.html"} {
		data, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		html := string(data)
		if strings.Count(html, scriptTag) != 1 {
			t.Errorf("%s must reference the shared client script exactly once", rel)
		}
		if scriptAt, headEnd := strings.Index(html, scriptTag), strings.Index(html, "</head>"); scriptAt < 0 || headEnd < 0 || scriptAt > headEnd {
			t.Errorf("%s must discover the shared client script in <head>", rel)
		}
		if strings.Contains(html, "var LP_BASE_PATH") || strings.Contains(html, "lp-copy-button") {
			t.Errorf("%s duplicates client JavaScript inline", rel)
		}
	}
	if !strings.Contains(client, "var LP_BASE_PATH") || !strings.Contains(client, "lp-copy-button") {
		t.Fatal("shared client asset is missing expected client behavior")
	}
	if strings.Contains(client, "lp-share-actions") {
		t.Fatal("default build retained opt-in sharing code")
	}
	for _, want := range []string{"requestAnimationFrame(runFrame)", "var grid = new Map()", "neighborIds = new Set()"} {
		if !strings.Contains(client, want) {
			t.Errorf("shared client asset is missing scalable graph behavior %q", want)
		}
	}
	if strings.Contains(client, "for (var k = 0; k < iterations; k++)") {
		t.Error("shared client asset retains the synchronous graph simulation loop")
	}

	oldPath := clientPath
	cfg.Features.Sharing = true
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	clientPath, client = readClientScript(t, siteDir)
	if clientPath == oldPath || !strings.Contains(client, "lp-share-actions") {
		t.Fatal("enabling sharing did not add or invalidate the client script")
	}
	noteHTML, err := os.ReadFile(filepath.Join(siteDir, "note", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(noteHTML), `class="lp-share-actions"`) {
		t.Fatal("sharing-enabled build is missing the page actions")
	}

	oldPath = clientPath
	cfg.Features.Search = false
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	clientPath, client = readClientScript(t, siteDir)
	if clientPath == oldPath {
		t.Fatal("feature change did not invalidate the client script path")
	}
	if strings.Contains(client, "lp-search-input") {
		t.Fatal("search-disabled build retained search UI code")
	}
	if _, err := os.Stat(filepath.Join(siteDir, filepath.FromSlash(oldPath))); !os.IsNotExist(err) {
		t.Fatalf("stale client script remains after a full rebuild: %v", err)
	}
}

// newTestProject creates a minimal project in a temp dir and chdirs into it
// (Builder resolves the project root from the working directory).
func TestBuildRejectsPageNamedAfterSectionFeed(t *testing.T) {
	dir := newTestProject(t)
	if err := os.MkdirAll(filepath.Join(dir, "posts"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"posts/hello.md":    "# Hello\n",
		"posts/feed.xml.md": "# Clash\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.com"
	_, err := New(cfg, Options{}).Build()
	if err == nil || !strings.Contains(err.Error(), `page "posts/feed.xml.md" publishes at /posts/feed.xml/, which is where leafpress writes the generated file posts/feed.xml`) {
		t.Fatalf("expected reserved artifact route error, got %v", err)
	}
	if strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("collision should be caught before writing output: %v", err)
	}
}

func newTestProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Note\n\nhello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

func assertNoOutputTransactions(t *testing.T, projectDir, outputDir string) {
	t.Helper()
	parent := filepath.Join(projectDir, filepath.Dir(outputDir))
	entries, err := os.ReadDir(parent)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(outputDir)
	stagePrefix := "." + base + outputStageInfix
	backupPrefix := "." + base + outputBackupInfix
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), stagePrefix) || strings.HasPrefix(entry.Name(), backupPrefix) {
			t.Errorf("output transaction artifact was not cleaned: %s", entry.Name())
		}
	}
}

func TestBuildRefusesProjectRootOutputWithoutDeletingSources(t *testing.T) {
	dir := newTestProject(t)
	cfg := config.Default()
	cfg.Build.OutputDir = "."

	if _, err := New(cfg, Options{}).Build(); err == nil {
		t.Fatal("Build should reject the project root as outputDir")
	}
	if _, err := os.Stat(filepath.Join(dir, "note.md")); err != nil {
		t.Fatalf("source file was removed: %v", err)
	}
}

func TestBuildRejectsConflictingOutputRoutes(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name: "page and section index",
			files: map[string]string{
				"notes.md":        "# Notes\n",
				"notes/_index.md": "# Notes Index\n",
			},
			want: `output route "/notes/"`,
		},
		{
			name: "page and automatic section",
			files: map[string]string{
				"notes.md":     "# Notes\n",
				"notes/one.md": "# One\n",
			},
			want: `output route "/notes/"`,
		},
		{
			name: "page and generated tags",
			files: map[string]string{
				"tags.md": "# Tags\n",
				"one.md":  "---\ntags: [go]\n---\n# One\n",
			},
			want: `output route "/tags/"`,
		},
		{
			name: "unsafe tag path",
			files: map[string]string{
				"one.md": "---\ntags: [../outside]\n---\n# One\n",
			},
			want: `invalid tag "../outside"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := newTestProject(t)
			for name, body := range tt.files {
				path := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}

			_, err := New(config.Default(), Options{}).Build()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Build error = %v, want containing %q", err, tt.want)
			}
			if _, err := os.Stat(filepath.Join(dir, "_site")); !os.IsNotExist(err) {
				t.Fatalf("failed build published output: %v", err)
			}
		})
	}
}

func TestBuildPreservesLongMarkdownLines(t *testing.T) {
	dir := newTestProject(t)
	longLine := strings.Repeat("long-content-", 10_000)
	if err := os.WriteFile(
		filepath.Join(dir, "note.md"),
		[]byte("---\ntitle: Long Note\n---\n"+longLine),
		0644,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, filepath.Join(dir, "_site", "note", "index.html"), longLine)
}

func TestBuildRejectsUnsafePageURLWithoutReplacingOutput(t *testing.T) {
	// Names must be creatable on every native CI platform; Windows cannot
	// create device names such as CON.md.
	for _, tt := range []struct{ file, want string }{
		{"NOTE/child.md", `generated section "NOTE"`}, // case-only collision with note.md
		{"&.md", `filename "&"`},                      // nothing URL-safe remains
	} {
		t.Run(tt.file, func(t *testing.T) {
			dir := newTestProject(t)
			if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte("# Published\n"), 0644); err != nil {
				t.Fatal(err)
			}
			builder := New(config.Default(), Options{})
			if _, err := builder.Build(); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(dir, "_site", "index.html")
			before, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(dir, filepath.FromSlash(tt.file))
			if err := os.MkdirAll(filepath.Dir(source), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(source, []byte("# Unsafe\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := builder.Build(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("build error = %v, want containing %q", err, tt.want)
			}
			after, err := os.ReadFile(output)
			if err != nil || string(after) != string(before) {
				t.Fatalf("failed build changed published output: %v", err)
			}
		})
	}
}

func TestBuildRefusesTraversalOutputWithoutDeletingOutsideFiles(t *testing.T) {
	parent := t.TempDir()
	garden := filepath.Join(parent, "garden")
	outside := filepath.Join(parent, "outside")
	if err := os.MkdirAll(garden, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(garden)

	cfg := config.Default()
	cfg.Build.OutputDir = "../outside"
	if _, err := New(cfg, Options{}).Build(); err == nil {
		t.Fatal("Build should reject an outputDir outside the project")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("outside file was removed: %v", err)
	}
}

func TestBuildRefusesUnownedCustomOutputWithoutDeletingIt(t *testing.T) {
	dir := newTestProject(t)
	notesDir := filepath.Join(dir, "notes")
	if err := os.MkdirAll(notesDir, 0755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(notesDir, "keep.md")
	if err := os.WriteFile(sentinel, []byte("# Keep"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Build.OutputDir = "notes"
	_, err := New(cfg, Options{}).Build()
	if err == nil || !strings.Contains(err.Error(), "does not own it") {
		t.Fatalf("Build should refuse an unowned custom directory, got %v", err)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("custom directory content was removed: %v", err)
	}
}

func TestBuildClaimsCustomOutputAndCleansItOnLaterBuilds(t *testing.T) {
	dir := newTestProject(t)
	cfg := config.Default()
	cfg.Build.OutputDir = "public"

	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatalf("first Build: %v", err)
	}
	marker := filepath.Join(dir, "public", outputOwnershipMarker)
	if data, err := os.ReadFile(marker); err != nil || string(data) != outputOwnershipContent {
		t.Fatalf("ownership marker = %q, %v", data, err)
	}
	stale := filepath.Join(dir, "public", "stale.txt")
	if err := os.WriteFile(stale, []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatalf("second Build: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("owned output was not cleaned; stat error = %v", err)
	}
}

func TestBuildStagesNestedCustomOutputBesideDestination(t *testing.T) {
	dir := newTestProject(t)
	cfg := config.Default()
	cfg.Build.OutputDir = filepath.Join("build", "site")

	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "site", outputOwnershipMarker)); err != nil {
		t.Fatalf("nested output was not published: %v", err)
	}
	assertNoOutputTransactions(t, dir, cfg.Build.OutputDir)
}

func TestBuildMigratesLegacyCustomOutput(t *testing.T) {
	dir := newTestProject(t)
	legacyDir := filepath.Join(dir, "dist")
	if err := os.MkdirAll(filepath.Join(legacyDir, "static", "leafpress"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "index.html"), []byte("legacy"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Build.OutputDir = "dist"
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatalf("Build should migrate recognizable legacy output: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacyDir, outputOwnershipMarker)); err != nil {
		t.Fatalf("legacy output was not claimed: %v", err)
	}
}

func TestBuildRefusesOutputThroughSymlinkOutsideProject(t *testing.T) {
	parent := t.TempDir()
	garden := filepath.Join(parent, "garden")
	outside := filepath.Join(parent, "outside")
	if err := os.MkdirAll(garden, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(garden, "linked")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	t.Chdir(garden)

	cfg := config.Default()
	cfg.Build.OutputDir = "linked/site"
	if _, err := New(cfg, Options{}).Build(); err == nil {
		t.Fatal("Build should reject an output path through an external symlink")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("outside file was removed: %v", err)
	}
}

func TestFailedFullBuildPreservesPublishedOutput(t *testing.T) {
	dir := newTestProject(t)
	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("first Build: %v", err)
	}

	pagePath := filepath.Join(dir, "_site", "note", "index.html")
	published, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(dir, "_site", "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	previousPage := b.pagesByPath["note.md"]

	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Updated\n\nnew content\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "static", "leafpress"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Build(); err == nil || !strings.Contains(err.Error(), "static/leafpress is reserved") {
		t.Fatalf("Build should fail after rendering staged pages, got %v", err)
	}

	got, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, published) {
		t.Error("failed build replaced the previously published page")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("failed build removed existing output: %v", err)
	}
	if b.pagesByPath["note.md"] != previousPage {
		t.Error("failed build did not restore the previous incremental cache")
	}
	assertNoOutputTransactions(t, dir, "_site")
}

func TestPromotionFailureRollsBackPublishedOutput(t *testing.T) {
	dir := newTestProject(t)
	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("first Build: %v", err)
	}

	pagePath := filepath.Join(dir, "_site", "note", "index.html")
	published, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	previousPage := b.pagesByPath["note.md"]
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Updated\n\nnew content\n"), 0644); err != nil {
		t.Fatal(err)
	}
	b.promoteHook = func() error { return errors.New("forced promotion failure") }

	if _, err := b.Build(); err == nil || !strings.Contains(err.Error(), "forced promotion failure") {
		t.Fatalf("Build should report the promotion failure, got %v", err)
	}
	got, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, published) {
		t.Error("promotion rollback did not restore the published page")
	}
	if b.pagesByPath["note.md"] != previousPage {
		t.Error("promotion rollback did not restore the previous incremental cache")
	}
	assertNoOutputTransactions(t, dir, "_site")

	b.promoteHook = nil
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build after rollback: %v", err)
	}
	got, err = os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(got, []byte("Updated")) {
		t.Error("successful retry did not publish the staged output")
	}
	assertNoOutputTransactions(t, dir, "_site")
}

func TestFailedInitialBuildDoesNotPublishPartialOutput(t *testing.T) {
	dir := newTestProject(t)
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("---\ntitle: Broken\n"), 0644); err != nil {
		t.Fatal(err)
	}

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err == nil {
		t.Fatal("Build should reject unclosed frontmatter")
	}
	if _, err := os.Stat(filepath.Join(dir, "_site")); !os.IsNotExist(err) {
		t.Fatalf("failed initial build published an output directory; stat error = %v", err)
	}
	if b.pages != nil {
		t.Error("failed initial build retained a partial incremental cache")
	}
	assertNoOutputTransactions(t, dir, "_site")
}

func TestBuildWritesDefaultFaviconsFromRegistry(t *testing.T) {
	dir := newTestProject(t)

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}

	// Literal public paths, independent of registry field plumbing: the base
	// template links {BasePath}/favicon.*, so these exact root locations are
	// the historical URL contract.
	for name, logicalPath := range map[string]string{
		"favicon.ico":       assets.BuiltinFaviconICO,
		"favicon.svg":       assets.BuiltinFaviconSVG,
		"favicon-96x96.png": assets.BuiltinFaviconPNG,
	} {
		builtin, ok := assets.BuiltinByLogicalPath(logicalPath)
		if !ok {
			t.Fatalf("registry missing %s", logicalPath)
		}
		got, err := os.ReadFile(filepath.Join(dir, "_site", name))
		if err != nil {
			t.Fatalf("favicon %s not written at site root: %v", name, err)
		}
		if !bytes.Equal(got, builtin.Content()) {
			t.Errorf("favicon %s does not match registry content", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "_site", "static", "leafpress", name)); !os.IsNotExist(err) {
			t.Errorf("favicon %s must not be materialized under static/leafpress", name)
		}
	}
}

func TestBuildPrefersUserFavicons(t *testing.T) {
	dir := newTestProject(t)
	custom := []byte("user icon bytes")
	if err := os.WriteFile(filepath.Join(dir, "favicon.ico"), custom, 0644); err != nil {
		t.Fatal(err)
	}

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "_site", "favicon.ico"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, custom) {
		t.Error("user favicon.ico was not preferred over the built-in")
	}

	// The other favicons still fall back to the registry.
	svg, err := os.ReadFile(filepath.Join(dir, "_site", "favicon.svg"))
	if err != nil {
		t.Fatal(err)
	}
	builtin, _ := assets.BuiltinByLogicalPath(assets.BuiltinFaviconSVG)
	if !bytes.Equal(svg, builtin.Content()) {
		t.Error("favicon.svg does not match registry content")
	}
}

func TestBuildMaterializesBuiltinFonts(t *testing.T) {
	dir := newTestProject(t)

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}

	// Every face used by the default theme must be on disk at its logical path
	// with registry content. Retained built-ins that are not selected are not
	// materialized.
	defaultFamilies := map[string]bool{
		config.Default().Theme.FontHeading: true,
		config.Default().Theme.FontBody:    true,
		config.Default().Theme.FontMono:    true,
	}
	for _, face := range assets.BuiltinFontFaces() {
		if !defaultFamilies[face.Family] {
			continue
		}
		builtin, _ := assets.BuiltinByLogicalPath(face.LogicalPath)
		got, err := os.ReadFile(filepath.Join(dir, "_site", filepath.FromSlash(face.LogicalPath)))
		if err != nil {
			t.Fatalf("font %s not materialized: %v", face.LogicalPath, err)
		}
		if !bytes.Equal(got, builtin.Content()) {
			t.Errorf("font %s does not match registry content", face.LogicalPath)
		}
	}

	// Each used family's OFL license text is exported alongside the fonts.
	for _, family := range []string{"Bricolage Grotesque", "Inter", "JetBrains Mono"} {
		licensePath, ok := assets.BuiltinFontLicense(family)
		if !ok {
			t.Fatalf("no license asset for %s", family)
		}
		if _, err := os.Stat(filepath.Join(dir, "_site", filepath.FromSlash(licensePath))); err != nil {
			t.Errorf("license %s not materialized: %v", licensePath, err)
		}
	}

	// @font-face lives in the shared stylesheet, not in every page head.
	css, err := os.ReadFile(filepath.Join(dir, "_site", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(css, []byte("@font-face")) {
		t.Error("style.css missing @font-face")
	}
	if !bytes.Contains(css, []byte(`url("static/leafpress/fonts/inter-normal-latin.woff2")`)) {
		t.Error("style.css font URLs must be site-relative")
	}
	page, err := os.ReadFile(filepath.Join(dir, "_site", "note", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page, []byte("@font-face")) {
		t.Error("@font-face must not be inlined into page heads")
	}
	if bytes.Contains(page, []byte("fonts.googleapis.com")) {
		t.Error("default build must not reference Google Fonts")
	}
}

func TestBuildUnbundledFamiliesWarnAndStayLocal(t *testing.T) {
	dir := newTestProject(t)

	cfg := config.Default()
	cfg.Theme.FontHeading = "Lobster"
	cfg.Theme.FontBody = "Lobster"
	cfg.Theme.FontMono = "Roboto Mono"
	b := New(cfg, Options{Offline: true})
	stats, err := b.Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "_site", "static", "leafpress", "fonts")); !os.IsNotExist(err) {
		t.Error("no built-in fonts should be materialized for unbundled families")
	}
	page, err := os.ReadFile(filepath.Join(dir, "_site", "note", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	// Self-contained by default: warning + system-stack fallback, no remote.
	if bytes.Contains(page, []byte("fonts.googleapis.com")) {
		t.Error("unbundled families must not load remotely without the opt-in")
	}
	if stats.WarningCount < 2 {
		t.Errorf("expected fallback warnings for Lobster and Roboto Mono, got %d", stats.WarningCount)
	}
}

func TestBuildWithCustomLocalFont(t *testing.T) {
	dir := newTestProject(t)
	fontDir := filepath.Join(dir, "static", "fonts")
	if err := os.MkdirAll(fontDir, 0755); err != nil {
		t.Fatal(err)
	}
	fontBytes := []byte("wOF2fakefont")
	if err := os.WriteFile(filepath.Join(fontDir, "my.woff2"), fontBytes, 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Theme.FontBody = "My Serif"
	cfg.Theme.Fonts = []config.FontFace{{Family: "My Serif", File: "static/fonts/my.woff2", Weight: "400 700"}}
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}

	// copyStatic ships the font file; the page references it locally.
	copied, err := os.ReadFile(filepath.Join(dir, "_site", "static", "fonts", "my.woff2"))
	if err != nil {
		t.Fatalf("custom font not copied: %v", err)
	}
	if !bytes.Equal(copied, fontBytes) {
		t.Error("copied font differs")
	}
	// @font-face rules live in the shared stylesheet, not page heads.
	css, err := os.ReadFile(filepath.Join(dir, "_site", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(css, []byte(`font-family: "My Serif"`)) {
		t.Error("custom @font-face missing from style.css")
	}
	if !bytes.Contains(css, []byte(`url("static/fonts/my.woff2")`)) {
		t.Error("custom font URL must be stylesheet-relative")
	}
	page, err := os.ReadFile(filepath.Join(dir, "_site", "note", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page, []byte("My+Serif")) || bytes.Contains(css, []byte("My+Serif")) {
		t.Error("declared family leaked into a remote font URL")
	}
}

func TestBuildFailsWhenCustomFontFileMissing(t *testing.T) {
	newTestProject(t)

	cfg := config.Default()
	cfg.Theme.Fonts = []config.FontFace{{Family: "Ghost", File: "static/fonts/ghost.woff2"}}
	b := New(cfg, Options{})
	if _, err := b.Build(); err == nil {
		t.Fatal("Build must fail when a declared font file does not exist")
	}
}

func TestBuildRejectsUserFilesInReservedNamespace(t *testing.T) {
	dir := newTestProject(t)
	reserved := filepath.Join(dir, "static", "leafpress")
	if err := os.MkdirAll(reserved, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(reserved, "mine.css"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	b := New(config.Default(), Options{})
	_, err := b.Build()
	if err == nil {
		t.Fatal("Build must reject user files under static/leafpress")
	}
	if !strings.Contains(err.Error(), "static/leafpress is reserved") {
		t.Fatalf("error must name the reserved namespace, got: %v", err)
	}
}

func TestBuildSelfHostsMermaidWhenUsed(t *testing.T) {
	dir := newTestProject(t)
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte(""+
		"# Note\n\n```mermaid\ngraph TD\n  A-->B\n```\n"), 0644); err != nil {
		t.Fatal(err)
	}

	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}

	jsPath := filepath.Join(dir, "_site", "static", "leafpress", "mermaid", "mermaid.min.js")
	got, err := os.ReadFile(jsPath)
	if err != nil {
		t.Fatalf("mermaid must materialize when diagrams are present: %v", err)
	}
	builtin, ok := assets.BuiltinByLogicalPath(assets.BuiltinMermaidJS)
	if !ok {
		t.Fatal("registry missing mermaid")
	}
	if !bytes.Equal(got, builtin.Content()) {
		t.Error("materialized mermaid does not match registry bytes")
	}
	lic := filepath.Join(dir, "_site", "static", "leafpress", "mermaid", "LICENSE.txt")
	if _, err := os.Stat(lic); err != nil {
		t.Fatalf("mermaid license must materialize: %v", err)
	}

	page, err := os.ReadFile(filepath.Join(dir, "_site", "note", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	if strings.Contains(html, "cdn.jsdelivr") || strings.Contains(html, "cdnjs") {
		t.Error("page must not load Mermaid from a third-party CDN")
	}
	clientPath, client := readClientScript(t, filepath.Join(dir, "_site"))
	if !strings.Contains(html, `src="/`+clientPath+`" defer`) {
		t.Error("page must load shared client script")
	}
	if !strings.Contains(client, "/static/leafpress/mermaid/mermaid.min.js") {
		t.Error("page must load self-hosted mermaid path")
	}
}

func TestBuildSkipsMermaidWhenUnused(t *testing.T) {
	dir := newTestProject(t)
	b := New(config.Default(), Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}
	jsPath := filepath.Join(dir, "_site", "static", "leafpress", "mermaid", "mermaid.min.js")
	if _, err := os.Stat(jsPath); !os.IsNotExist(err) {
		t.Error("mermaid must not materialize when no diagrams are present")
	}
}

func TestBuildEmitsSearchIndexWhenSearchUIDisabled(t *testing.T) {
	dir := newTestProject(t)
	// Link target so the page has a wikilink for preview script attachment.
	if err := os.WriteFile(filepath.Join(dir, "other.md"), []byte("# Other\n\nbody\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Note\n\nSee [[other]].\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Features.Search = false
	cfg.Features.Graph = false
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}

	indexPath := filepath.Join(dir, "_site", "search-index.json")
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("search-index.json must be emitted when search UI is off: %v", err)
	}
	if !strings.Contains(string(data), `"title": "Note"`) || !strings.Contains(string(data), `/note/`) {
		t.Errorf("search-index.json missing expected page entries: %s", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "_site", "graph.json")); !os.IsNotExist(err) {
		t.Error("graph.json must not be emitted when graph is disabled")
	}

	page, err := os.ReadFile(filepath.Join(dir, "_site", "note", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)
	if strings.Contains(html, `class="lp-search-toggle"`) {
		t.Error("search UI toggle must stay off when search is false")
	}
	clientPath, client := readClientScript(t, filepath.Join(dir, "_site"))
	if !strings.Contains(html, `src="/`+clientPath+`" defer`) {
		t.Error("page must load shared client script")
	}
	if !strings.Contains(client, "search-index.json") {
		t.Error("link preview script must still reference search-index.json")
	}
}

func TestBuildGraphEdgesDoNotDependOnBacklinks(t *testing.T) {
	dir := newTestProject(t)
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Note\n\n[[other]] and [[Other]] and [[Note]]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.md"), []byte("# Other\n\nbody\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Features.Graph = true
	cfg.Features.Backlinks = false
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatalf("Build: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "_site", "graph.json"))
	if err != nil {
		t.Fatal(err)
	}
	graph := string(data)
	if got := strings.Count(graph, `"source": "note"`); got != 1 {
		t.Fatalf("note edge count = %d, want 1: %s", got, graph)
	}
	if !strings.Contains(graph, `"target": "other"`) {
		t.Fatalf("graph is missing note -> other: %s", graph)
	}
}

func TestBuildIgnoresWikilinksOutsideMarkdownText(t *testing.T) {
	dir := newTestProject(t)
	source := `# Note

` + "`[[target]]`" + `

` + "```\n[[target]]\n```" + `

\[[target]]

[label [[target]]](https://example.com)

<span data-note="[[target]]">HTML</span>
`
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "target.md"), []byte("# Target\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileNotContains(t, filepath.Join(dir, "_site", "target", "index.html"), `class="lp-backlink"`)
	assertFileNotContains(t, filepath.Join(dir, "_site", "graph.json"), `"source": "note"`)
}

func TestBuildGeneratesPagesForInlineTags(t *testing.T) {
	dir := newTestProject(t)
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Note\n\nWorking on #LeafPress and `#ignored`.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}

	pagePath := filepath.Join(dir, "_site", "note", "index.html")
	assertFileContains(t, pagePath, `class="lp-tag lp-inline-tag" href="/tags/leafpress/"`)
	assertFileContains(t, filepath.Join(dir, "_site", "tags", "leafpress", "index.html"), ">Note<")
	if _, err := os.Stat(filepath.Join(dir, "_site", "tags", "ignored", "index.html")); !os.IsNotExist(err) {
		t.Fatalf("inline-code tag page should not exist: %v", err)
	}
}

func TestBuildCustomFavicon(t *testing.T) {
	dir := newTestProject(t)
	if err := os.MkdirAll(filepath.Join(dir, "static", "uploads"), 0755); err != nil {
		t.Fatal(err)
	}
	data := []byte("custom raster bytes copied unchanged")
	if err := os.WriteFile(filepath.Join(dir, "static", "uploads", "icon.png"), data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "favicon.ico"), []byte("old override"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	b := New(cfg, Options{})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	cfg.Site.Favicon = "/static/uploads/icon.png"
	cfg.Site.BaseURL = "https://example.com/garden"
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "_site", "static", "uploads", "icon.png"))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("copied image = %q, %v", got, err)
	}
	for _, name := range []string{"favicon.ico", "favicon.svg", "favicon-96x96.png"} {
		if _, err := os.Stat(filepath.Join(dir, "_site", name)); !os.IsNotExist(err) {
			t.Errorf("unexpected root favicon %s: %v", name, err)
		}
	}
	html, err := os.ReadFile(filepath.Join(dir, "_site", "note", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), `<link rel="apple-touch-icon" href="/garden/static/uploads/icon.png">`) {
		t.Error("custom favicon not threaded into CLI head")
	}
	cfg.Site.Favicon = "/outside.png"
	if _, err := New(cfg, Options{}).Build(); err == nil || !strings.Contains(err.Error(), "site.favicon must point under /static/") {
		t.Fatalf("outside static error = %v", err)
	}
}

func TestBuildCustomFooterFromConfig(t *testing.T) {
	dir := newTestProject(t)
	if err := os.WriteFile(filepath.Join(dir, "_index.md"), []byte("# Home\n"), 0644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "leafpress.json")
	if err := os.WriteFile(path, []byte(`{"site":{"footer":"  My <garden> & \"notes\"  ","author":"Author"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"index.html", "note/index.html", "404.html"} {
		data, err := os.ReadFile(filepath.Join(dir, "_site", rel))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			`<span class="lp-footer-text">My &lt;garden&gt; &amp; &#34;notes&#34;</span>`,
			`Grown with <a href="https://leafpress.in" target="_blank" rel="noopener noreferrer">leafpress</a>`,
		} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s missing %q", rel, want)
			}
		}
		if strings.Contains(string(data), "&copy; Author.") {
			t.Errorf("%s did not override author", rel)
		}
	}
}

func TestBuildRefusesToDeleteNotesInManagedOutput(t *testing.T) {
	for _, out := range []string{"_site", "public", filepath.Join("generated", "garden")} {
		t.Run(out, func(t *testing.T) {
			root := newTestProject(t)
			cfg := config.Default()
			cfg.Build.OutputDir = out
			b := New(cfg, Options{Offline: true})
			if _, err := b.Build(); err != nil {
				t.Fatal(err)
			}
			note := filepath.Join(out, "note", "private.md")
			if err := os.WriteFile(note, []byte("---\ndraft: true\n---\nOriginal"), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := b.Build(); err == nil || !strings.Contains(err.Error(), "private.md") {
				t.Fatalf("expected a warning naming the source file, got %v", err)
			}
			assertFileContains(t, note, "Original")
			assertFileContains(t, filepath.Join(out, "note", "index.html"), "hello")
			assertNoOutputTransactions(t, root, out)
		})
	}
}

func TestBuildRefusesOnlyUnmanagedNestedMarkdown(t *testing.T) {
	newTestProject(t)
	if err := os.Mkdir("static", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("static/example.md", []byte("Download"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	for _, output := range []string{"public", "public/site", "public"} {
		cfg.Build.OutputDir = output
		if _, err := New(cfg, Options{Offline: true}).Build(); err != nil {
			t.Fatalf("build to %s: %v", output, err)
		}
	}
	if err := os.MkdirAll("public/manual/static", 0755); err != nil {
		t.Fatal(err)
	}
	const path = "public/manual/static/note.md"
	if err := os.WriteFile(path, []byte("Source"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, Options{Offline: true}).Build(); err == nil || !strings.Contains(err.Error(), "note.md") {
		t.Fatalf("expected a refusal naming the nested source: %v", err)
	}
	assertFileContains(t, path, "Source")
}

func TestStaticMarkdownDownloadsRemainVerbatim(t *testing.T) {
	newTestProject(t)
	if err := os.Mkdir("static", 0755); err != nil {
		t.Fatal(err)
	}
	const body = "---\ndraft: true\n---\nExample template"
	if err := os.WriteFile("static/template.md", []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Build.Publish = "explicit"
	b := New(cfg, Options{Offline: true})
	for range 2 {
		if _, err := b.Build(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile("_site/static/template.md")
		if err != nil || string(data) != body {
			t.Fatalf("download = %q, %v", data, err)
		}
	}
}

func TestNativeUnicodeTagPages(t *testing.T) {
	dir := newTestProject(t)
	note := filepath.Join(dir, "note.md")
	data := "---\ntags: [हिन्दी, Café]\n---\nAlso #हिन्दी and #Cafe\u0301."
	if err := os.WriteFile(note, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("other.md", []byte("More #cafe\u0301."), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.com"
	b := New(cfg, Options{Offline: true, Strict: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/tags/हिन्दी/index.html", "/note/")
	assertFileContains(t, "_site/note/index.html", ">#हिन्दी</a>", ">#Cafe\u0301</a>")
	const tag = "_site/tags/café/"
	for _, file := range []string{"index.html", "feed.xml"} {
		assertFileContains(t, tag+file, "/note/", "/other/")
	}
	other := filepath.Join(dir, "other.md")
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RebuildIncremental(other, ChangeDelete); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, tag+"index.html", "/note/")
	assertFileNotContains(t, tag+"index.html", "/other/")
}

func TestDisabledWikiLinksInPreview(t *testing.T) {
	dir := newTestProject(t)
	path := filepath.Join(dir, "source.md")
	cfg := config.Default()
	cfg.Features.Wikilinks = false
	b := New(cfg, Options{Strict: true})
	for i, body := range []string{"[[note]]", "Edited [[note]] and [[missing]]"} {
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := b.Build(); err != nil {
				t.Fatal(err)
			}
		} else if _, err := b.RebuildIncremental(path, ChangeModify); err != nil {
			t.Fatal(err)
		}
		assertFileContains(t, "_site/source/index.html", "[[note]]")
		assertFileNotContains(t, "_site/note/index.html", `class="lp-backlink"`)
		assertFileNotContains(t, "_site/graph.json", `"source": "source"`)
	}
}

func TestLiteralCalloutTitleInBuild(t *testing.T) {
	newTestProject(t)
	if err := os.WriteFile("source.md", []byte("> [!tip] [[note]] #onlytitle\n> Body #onlybody"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(config.Default(), Options{Strict: true}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileNotContains(t, "_site/graph.json", `"source": "source"`, "onlytitle")
	assertFileNotContains(t, "_site/note/index.html", `class="lp-backlink"`)
	assertFileContains(t, "_site/tags/index.html", "/tags/onlybody/")
	assertFileNotContains(t, "_site/tags/index.html", "onlytitle")
}

func TestIndexOnlySearchFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("_index.md", []byte("Intro"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Features.Search = false
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("_site/search-index.json")
	if err != nil || strings.TrimSpace(string(data)) != "[]" {
		t.Fatalf("search file = %s, %v", data, err)
	}
}

func TestFootnoteMarkersInExcerpts(t *testing.T) {
	newTestProject(t)
	if err := os.WriteFile("year.md", []byte("In 2024[^1].\n\n[^1]: Source."), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org"
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/year/index.html", `name="description" content="In 2024. Source."`, `class="footnote-ref"`)
	for _, file := range []string{"_site/search-index.json", "_site/feed.xml"} {
		assertFileContains(t, file, "In 2024. Source.")
	}
}

func TestFormattedTextInSearchAndDescription(t *testing.T) {
	newTestProject(t)
	if err := os.WriteFile("note.md", []byte("foo**bar**baz and H<sub>2</sub>O."), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/search-index.json", "foobarbaz and H2O.")
	assertFileContains(t, "_site/note/index.html", `name="description" content="foobarbaz and H2O."`)
}

func TestMermaidSearchAndTime(t *testing.T) {
	newTestProject(t)
	md := "Intro.\n\n```mermaid\ngraph TD\n" + strings.Repeat("Needle --> Example\n", 160) + "```\n\nAfter."
	if err := os.WriteFile("note.md", []byte(md), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Site.BaseURL = "https://example.org"
	if _, err := New(cfg, Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "Needle", "1 min read", `name="description" content="Intro. After."`)
	for _, file := range []string{"_site/search-index.json", "_site/feed.xml"} {
		assertFileNotContains(t, file, "Needle")
		assertFileContains(t, file, "Intro. After.")
	}
}

func TestYouTubeLabelsAndTime(t *testing.T) {
	newTestProject(t)
	const url = "https://youtu.be/abcdefghijk?t=1m30s"
	if err := os.WriteFile("note.md", []byte("[Watch]("+url+")\n\n"+url), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", `href="`+url+`"`, `src="https://www.youtube-nocookie.com/embed/abcdefghijk?start=90"`, `title="YouTube video player"`)
}

func TestNativeSuperscript(t *testing.T) {
	newTestProject(t)
	if err := os.WriteFile("note.md", []byte("Use m^2^ and x^12^.\n\n## Area m^2^"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "Use m<sup>2</sup> and x<sup>12</sup>.", "Use m2 and x12.", `href="#area-m2"`)
	assertFileContains(t, "_site/search-index.json", "Use m2 and x12.")
}

func TestNativeHighlight(t *testing.T) {
	newTestProject(t)
	if err := os.WriteFile("note.md", []byte("Choose ==one **word**==."), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(config.Default(), Options{}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "Choose <mark>one <strong>word</strong></mark>.", `name="description" content="Choose one word."`)
	assertFileContains(t, "_site/search-index.json", "Choose one word.")
}
