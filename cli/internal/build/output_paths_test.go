package build

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shivamx96/leafpress/core/config"
)

func TestNativeBuildSkipsCurrentAndPreviousOutput(t *testing.T) {
	for _, dest := range []string{"generated/public", "next"} {
		t.Run(dest, func(t *testing.T) {
			newTestProject(t)
			if err := os.Mkdir("static", 0755); err != nil {
				t.Fatal(err)
			}
			const asset = "static/example.md"
			if err := os.WriteFile(asset, []byte("OldSampleText"), 0644); err != nil {
				t.Fatal(err)
			}
			cfg := config.Default()
			cfg.Site.BaseURL = "https://example.com"
			cfg.Build.OutputDir = "generated/public"
			if _, err := New(cfg, Options{Offline: true}).Build(); err != nil {
				t.Fatal(err)
			}
			assertFileContains(t, "generated/public/static/example.md", "OldSampleText")
			if err := os.Remove(asset); err != nil {
				t.Fatal(err)
			}
			if dest == cfg.Build.OutputDir {
				// Exercise migration of a legacy build without a marker.
				if err := os.WriteFile(filepath.Join(dest, "index.html"), []byte("legacy"), 0644); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(filepath.Join(dest, outputOwnershipMarker)); err != nil {
					t.Fatal(err)
				}
			}
			cfg.Build.OutputDir = dest
			if _, err := New(cfg, Options{Offline: true}).Build(); err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{"search-index.json", "feed.xml"} {
				assertFileNotContains(t, filepath.Join(dest, file), "OldSampleText", "generated/public/static/example")
			}
			if _, err := os.Stat(filepath.Join(dest, "generated/public/static/example/index.html")); !os.IsNotExist(err) {
				t.Fatalf("stale download was published as a page: %v", err)
			}
		})
	}
}

func TestNativeIrregularMarkerDoesNotAuthorizeReplacingOutput(t *testing.T) {
	newTestProject(t)
	marker := filepath.Join("_site", outputOwnershipMarker)
	if err := os.MkdirAll(marker, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(marker, "keep.txt")
	if err := os.WriteFile(file, []byte("Keep me"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(config.Default(), Options{Offline: true}).Build(); err == nil {
		t.Fatal("replaced a directory containing an invalid ownership marker")
	}
	assertFileContains(t, file, "Keep me")
}

func TestNativePreviousOutputWarnsAboutHiddenNotes(t *testing.T) {
	newTestProject(t)
	cfg := config.Default()
	cfg.Build.OutputDir = "public"
	if _, err := New(cfg, Options{Offline: true}).Build(); err != nil {
		t.Fatal(err)
	}
	const note = "public/mine.md"
	if err := os.WriteFile(note, []byte("Unnoticed source"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg.Build.OutputDir = "dist"
	stats, err := New(cfg, Options{Offline: true}).Build()
	if err != nil || stats.WarningCount != 1 {
		t.Fatalf("expected one warning about the previous output, got %+v, %v", stats, err)
	}
	assertFileNotContains(t, "dist/search-index.json", "Unnoticed source")
	if _, err := New(cfg, Options{Offline: true, Strict: true}).Build(); err == nil {
		t.Fatal("strict build ignored source file hidden by old output marker")
	}
	assertFileContains(t, note, "Unnoticed source")
}

func TestNativeBuildOnlyPrunesValidOutputMarkers(t *testing.T) {
	newTestProject(t)
	for _, dir := range []string{"public", "other", "old"} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join("public", outputOwnershipMarker), 0755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		"public/source.md":               "Real source",
		"other/note.md":                  "Another source",
		"other/" + outputOwnershipMarker: "leafpress-output-v0\n",
		"old/" + outputOwnershipMarker:   outputOwnershipContent,
		"old/download.md":                "---\ntitle: [\n---\nThis would fail to parse",
	} {
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := New(config.Default(), Options{Offline: true}).Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/public/source/index.html", "Real source")
	assertFileContains(t, "_site/other/note/index.html", "Another source")
}
