package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunNewCreatesNestedPage(t *testing.T) {
	project := t.TempDir()
	t.Chdir(project)

	if err := runNew(nil, []string{"Field Notes/Éclair Ideas"}); err != nil {
		t.Fatal(err)
	}
	pagePath := filepath.Join(project, "field-notes", "éclair-ideas.md")
	data, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `title: "Éclair Ideas"`) {
		t.Fatalf("generated page has incorrect Unicode title:\n%s", data)
	}
}

func TestRunNewRejectsAbsoluteDestination(t *testing.T) {
	project := t.TempDir()
	t.Chdir(project)
	outPath := filepath.Join(t.TempDir(), "outside-page.md")

	err := runNew(nil, []string{strings.TrimSuffix(outPath, ".md")})
	if err == nil || !strings.Contains(err.Error(), "must stay inside the project") {
		t.Fatalf("runNew error = %v, want containment error", err)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("page was created outside project: %v", err)
	}
}

func TestRunNewRejectsSymlinkEscape(t *testing.T) {
	project := t.TempDir()
	outside := t.TempDir()
	t.Chdir(project)
	if err := os.Symlink(outside, filepath.Join(project, "linked")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	err := runNew(nil, []string{"linked/page"})
	if err == nil {
		t.Fatal("runNew should reject a symlink that leaves the project")
	}
	if _, err := os.Stat(filepath.Join(outside, "page.md")); !os.IsNotExist(err) {
		t.Fatalf("page was created through escaping symlink: %v", err)
	}
}

func TestRunNewDoesNotOverwriteExistingPage(t *testing.T) {
	project := t.TempDir()
	t.Chdir(project)
	pagePath := filepath.Join(project, "existing.md")
	if err := os.WriteFile(pagePath, []byte("keep me"), 0644); err != nil {
		t.Fatal(err)
	}

	err := runNew(nil, []string{"existing"})
	if err == nil || !strings.Contains(err.Error(), "file already exists") {
		t.Fatalf("runNew error = %v, want existing-file error", err)
	}
	data, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep me" {
		t.Fatalf("existing page was changed: %q", data)
	}
}

func TestGenerateTitleHandlesUnicode(t *testing.T) {
	if got := generateTitle("éclair-notes"); got != "Éclair Notes" {
		t.Fatalf("generateTitle = %q, want %q", got, "Éclair Notes")
	}
}

func TestRunNewRejectsConfiguredAndPreviousOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	old := cfgFile
	t.Cleanup(func() { cfgFile = old })
	cfgFile = "preview.json"
	if err := os.WriteFile(cfgFile, []byte(`{"build":{"outputDir":"generated/site"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("previous", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("previous/.leafpress-output", []byte("leafpress-output-v1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"generated/site/notes/one", "previous/notes/two"} {
		if err := runNew(nil, []string{name}); err == nil || !strings.Contains(err.Error(), "output directory") {
			t.Fatalf("new %s: %v", name, err)
		}
		if _, err := os.Stat(filepath.Dir(name)); !os.IsNotExist(err) {
			t.Fatalf("created a directory before refusing %q: %v", name, err)
		}
	}
	if err := runNew(nil, []string{"generated/site-notes/three"}); err != nil {
		t.Fatal(err)
	}
}

func TestRunNewRejectsAliasIntoManagedOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("public/nested", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("public/.leafpress-output", []byte("leafpress-output-v1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("public", "nested"), "alias"); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := runNew(nil, []string{"alias/deeper/note"}); err == nil || !strings.Contains(err.Error(), "output directory") {
		t.Fatalf("new through output alias: %v", err)
	}
}

func TestRunNewRejectsWorkingDirectoryInsideOutput(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.WriteFile("leafpress.json", []byte(`{"build":{"outputDir":"dist/site"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dist/site/notes", "old/notes"} {
		if err := os.MkdirAll(name, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("old/.leafpress-output", []byte("leafpress-output-v1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old", "old/notes", "dist/site/notes"} {
		t.Chdir(filepath.Join(root, name))
		err := runNew(nil, []string{"nested/private"})
		if err == nil || !strings.Contains(err.Error(), "output") {
			t.Fatalf("new from %s: %v", name, err)
		}
		if _, err := os.Stat("nested"); !os.IsNotExist(err) {
			t.Fatalf("created a directory under %s: %v", name, err)
		}
	}
}

func TestRunNewRejectsStaticDrafts(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := runNew(nil, []string{"Static/notes/private"}); err == nil || !strings.Contains(err.Error(), "static") {
		t.Fatalf("static draft: %v", err)
	}
	if _, err := os.Stat("static"); !os.IsNotExist(err) {
		t.Fatalf("created a directory before rejecting a draft: %v", err)
	}
	for _, allowed := range []string{"static-notes/one", "notes/static/two"} {
		if err := runNew(nil, []string{allowed}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunNewRejectsAliasIntoStatic(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("static/files", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("static", "files"), "downloads"); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := runNew(nil, []string{"downloads/new/private"}); err == nil || !strings.Contains(err.Error(), "static") {
		t.Fatalf("static alias: %v", err)
	}
	if _, err := os.Stat("static/files/new"); !os.IsNotExist(err) {
		t.Fatalf("created a directory inside static: %v", err)
	}
}

func TestRunNewRejectsWorkingDirectoryInsideStatic(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if err := os.WriteFile("leafpress.json", []byte(`{"build":{"publish":"explicit"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"static", "static/files", "notes/static"} {
		cwd := filepath.Join(root, dir)
		if err := os.MkdirAll(cwd, 0755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(cwd)
		err := runNew(nil, []string{"private"})
		if dir == "notes/static" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "static") {
			t.Fatalf("new under %s: %v", dir, err)
		}
		if _, err := os.Stat("private.md"); !os.IsNotExist(err) {
			t.Fatalf("created a draft under %s: %v", dir, err)
		}
	}
}

func TestRunNewPreservesCombiningMarks(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct{ name, path, title string }{
		{"हिन्दी", "हिन्दी.md", "हिन्दी"},
		{"हिन्दी/Cafe\u0301 Notes", "हिन्दी/cafe\u0301-notes.md", "Cafe\u0301 Notes"},
		{"a\u0323\u0301", "a\u0323\u0301.md", "A\u0323\u0301"},
	} {
		if err := runNew(nil, []string{tc.name}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(tc.path)
		if err != nil || !strings.Contains(string(data), `title: "`+tc.title+`"`) {
			t.Errorf("new %q: wanted %q with title %q, got %s, %v", tc.name, tc.path, tc.title, data, err)
		}
	}
	for _, invalid := range []string{"\u0301", "☀️"} {
		if err := runNew(nil, []string{invalid}); err == nil {
			t.Errorf("accepted name without a base character %q", invalid)
		}
	}
}
