package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/shivamx96/leafpress/core/config"
)

func TestNativeBuildThroughJunction(t *testing.T) {
	root := newTestProject(t)
	link := filepath.Join(t.TempDir(), "garden")
	if output, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", link, root).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v: %s", err, output)
	}
	resolved, err := resolveGardenRoot(link)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.IsDir() {
		t.Fatalf("resolved root %q is not traversable: %v", resolved, err)
	}
	t.Chdir(link)
	b := New(config.Default(), Options{Strict: true, Offline: true})
	if _, err := b.Build(); err != nil {
		t.Fatal(err)
	}
	assertFileContains(t, "_site/note/index.html", "hello")
	assertFileContains(t, "_site/search-index.json", "/note/")
}
