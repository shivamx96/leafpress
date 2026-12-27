package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Exercise an installed executable, filesystem events, and HTTP responses on
// the runner's OS. Cross-compiling alone cannot validate these behaviors.
func TestNativeInstallBuildAndWatch(t *testing.T) {
	binDir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	install := exec.CommandContext(ctx, "go", "install", "-mod=readonly", ".")
	install.Env = append(os.Environ(), "GOBIN="+binDir, "GOWORK=off")
	if output, err := install.CombinedOutput(); err != nil {
		t.Fatalf("install: %v\n%s", err, output)
	}
	binary := filepath.Join(binDir, "leafpress")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	garden := filepath.Join(t.TempDir(), "garden with spaces")
	if err := os.Mkdir(garden, 0755); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = garden
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, output)
		}
	}
	run("version")

	// Usage mistakes print help; runtime failures print only the error.
	fail := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = garden
		output, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("%v succeeded, want failure\n%s", args, output)
		}
		return string(output)
	}
	if output := fail("build", "--no-such-flag"); !strings.Contains(output, "Usage:") {
		t.Errorf("unknown flag should print usage:\n%s", output)
	}
	if err := os.WriteFile(filepath.Join(garden, "broken.json"), []byte(`{"sitee": {}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if output := fail("build", "--config", "broken.json"); strings.Contains(output, "Usage:") {
		t.Errorf("config error should not print usage:\n%s", output)
	}
	if err := os.Remove(filepath.Join(garden, "broken.json")); err != nil {
		t.Fatal(err)
	}

	run("init")
	run("new", "notes/native-page")
	if err := os.WriteFile(filepath.Join(garden, "index.md"), []byte("# Native garden\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run("build", "--strict")
	if _, err := os.Stat(filepath.Join(garden, "_site", "notes", "native-page", "index.html")); !os.IsNotExist(err) {
		t.Fatalf("new draft was published: %v", err)
	}
	note := filepath.Join(garden, "notes", "native-page.md")
	if err := os.WriteFile(note, []byte("# Native published page\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run("build", "--strict")
	if _, err := os.Stat(filepath.Join(garden, "_site", "notes", "native-page", "index.html")); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	logPath := filepath.Join(t.TempDir(), "serve.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	// A selected config can live outside the garden. Its directory must
	// be watched even though the Markdown files live elsewhere.
	preview := filepath.Join(t.TempDir(), "preview.json")
	writePreview := func(data string) {
		t.Helper()
		if err := os.WriteFile(preview, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	writePreview(`{"site":{"title":"Preview"},"build":{"ignore":["notes/**"]}}`)
	serve := exec.CommandContext(ctx, binary, "serve", "--port", strconv.Itoa(port), "--config", preview, "--offline", "--verbose")
	serve.Dir, serve.Stdout, serve.Stderr = garden, logFile, logFile
	// A logical working directory that is itself a link must not hide
	// the garden from the initial scan or subsequent note events.
	if runtime.GOOS != "windows" {
		alias := filepath.Join(t.TempDir(), "garden-link")
		if err := os.Symlink(garden, alias); err != nil {
			t.Fatal(err)
		}
		serve.Dir = alias
		serve.Env = append(os.Environ(), "PWD="+alias)
	}
	if err := serve.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = serve.Process.Kill()
		_ = serve.Wait()
		if t.Failed() {
			data, _ := os.ReadFile(logPath)
			t.Logf("serve log:\n%s", data)
		}
	})
	waitFor := func(description string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if ready() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", description)
	}
	var baseURL string
	address := regexp.MustCompile(`Server running at (http://[^\s]+)`)
	waitFor("watcher and server startup", func() bool {
		data, _ := os.ReadFile(logPath)
		match := address.FindStringSubmatch(string(data))
		if len(match) != 2 {
			return false
		}
		baseURL = match[1]
		return true
	})
	client := &http.Client{Timeout: time.Second}
	hasPage := func(path, want string) bool {
		response, err := client.Get(baseURL + path)
		if err != nil {
			return false
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return err == nil && response.StatusCode == http.StatusOK && strings.Contains(string(body), want)
	}
	waitFor("published home", func() bool { return hasPage("", "Native garden") })
	// Removing the ignore rule must install a directory watch as well
	// as publishing the previously excluded note.
	writePreview(`{"site":{"title":"Reloaded preview"},"build":{"outputDir":"public"}}`)
	waitFor("selected config reload", func() bool { return hasPage("notes/native-page/", "Reloaded preview") })
	if err := os.WriteFile(filepath.Join(garden, "leafpress.json"), []byte(`{"build":{"publish":"explicit"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	generated := filepath.Join(garden, "public", "example.md")
	if err := os.WriteFile(generated, []byte("OutputProbe"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte("# Native watcher refreshed\n"), 0644); err != nil {
		t.Fatal(err)
	}
	waitFor("filesystem edit to rebuild the served page", func() bool { return hasPage("notes/native-page/", "Native watcher refreshed") })

	if hasPage("public/example/", "OutputProbe") || hasPage("search-index.json", "OutputProbe") {
		t.Fatal("preview published an edit from its own output")
	}
	if err := os.Remove(generated); err != nil {
		t.Fatal(err)
	}

	// An unresolved link introduced by an edit should identify the
	// source and target even without a full rebuild.
	if err := os.WriteFile(note, []byte("# Native watcher refreshed\n\n[[missing-preview]]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	waitFor("incremental warning", func() bool {
		data, _ := os.ReadFile(logPath)
		return strings.Contains(string(data), filepath.Join("notes", "native-page.md")+": broken link: [[missing-preview]]")
	})
	if output := fail("build", "--strict", "--config", preview); !strings.Contains(output, "native-page.md: broken link: [[missing-preview]]") {
		t.Fatalf("strict build missing warning: %s", output)
	}

	// Ctrl+C is a normal way to stop the preview. Windows cannot deliver an
	// interrupt to a child process, so the shutdown path is covered there by
	// the server package tests.
	if runtime.GOOS != "windows" {
		if err := serve.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		if err := serve.Wait(); err != nil {
			t.Errorf("serve exited with %v after Ctrl+C, want success", err)
		}
		if data, _ := os.ReadFile(logPath); strings.Contains(string(data), "Error:") {
			t.Errorf("serve reported an error after Ctrl+C:\n%s", data)
		}
	}
}
