package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shivamx96/leafpress/cli/internal/build"
	"github.com/shivamx96/leafpress/core/config"
	"github.com/spf13/cobra"
)

func initCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Initialize a new leafpress site in the current directory",
		Long: `Scaffolds leafpress.json and optional style.css in current directory.
If no markdown files exist, creates a sample index.md.`,
		RunE: runInit,
	}
}

func runInit(cmd *cobra.Command, args []string) error {
	cwd, err := build.GardenRoot()
	if err != nil {
		return fmt.Errorf("failed to get current directory: %w", err)
	}

	// Check if config already exists. Scaffold whichever file --config
	// selected: silently writing leafpress.json instead would leave the
	// project without the config every later command goes on to read.
	configName := getConfigPath()
	configPath := configName
	if !filepath.IsAbs(configPath) {
		configPath = filepath.Join(cwd, configPath)
	}
	if _, err := os.Stat(configPath); err == nil {
		return fmt.Errorf("%s already exists. Remove it first to reinitialize", configName)
	}

	// Create default config
	cfg := config.Default()
	if err := config.Write(configPath, cfg); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	fmt.Printf("Created %s\n", configName)

	// Create style.css
	stylePath := filepath.Join(cwd, "style.css")
	if _, err := os.Stat(stylePath); os.IsNotExist(err) {
		styleContent := `/* leafpress Custom Styles
 * Override CSS variables or add custom rules below.
 * See: https://leafpress.in/guide/theming/
 *
 * Available variables:
 * --lp-font-heading, --lp-font-body, --lp-font-mono, --lp-accent,
 * --lp-bg, --lp-text, --lp-text-muted, --lp-border, --lp-code-bg,
 * --lp-max-width
 */
`
		if err := os.WriteFile(stylePath, []byte(styleContent), 0644); err != nil {
			return fmt.Errorf("failed to write style.css: %w", err)
		}
		fmt.Println("Created style.css")
	}

	// Create static directory
	staticDir := filepath.Join(cwd, "static")
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		if err := os.MkdirAll(staticDir, 0755); err != nil {
			return fmt.Errorf("failed to create static directory: %w", err)
		}
		for _, dir := range []string{"images", "video", "audio"} {
			mediaDir := filepath.Join(staticDir, dir)
			if err := os.MkdirAll(mediaDir, 0755); err != nil {
				return fmt.Errorf("failed to create static/%s directory: %w", dir, err)
			}
		}
		fmt.Println("Created static/images/, static/video/, static/audio/")
	}

	// Update .gitignore
	gitignorePath := filepath.Join(cwd, ".gitignore")
	gitignoreEntries := "\n# leafpress\n_site/\n"

	existing, err := os.ReadFile(gitignorePath)
	if os.IsNotExist(err) {
		if err := os.WriteFile(gitignorePath, []byte(gitignoreEntries[1:]), 0644); err != nil {
			return fmt.Errorf("failed to write .gitignore: %w", err)
		}
		fmt.Println("Created .gitignore")
	} else if err != nil {
		return fmt.Errorf("failed to read .gitignore: %w", err)
	} else if !ignoresSiteOutput(string(existing)) {
		f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return fmt.Errorf("failed to open .gitignore: %w", err)
		}
		defer f.Close()
		if _, err := f.WriteString(gitignoreEntries); err != nil {
			return fmt.Errorf("failed to append to .gitignore: %w", err)
		}
		fmt.Println("Updated .gitignore")
	}

	// Check if any markdown files exist, if not create index.md
	hasMarkdown := false
	filepath.Walk(cwd, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && filepath.Ext(path) == ".md" {
			// Skip docs directory
			rel, _ := filepath.Rel(cwd, path)
			if len(rel) > 4 && rel[:4] == "docs" {
				return nil
			}
			hasMarkdown = true
			return filepath.SkipAll
		}
		return nil
	})

	if !hasMarkdown {
		indexPath := filepath.Join(cwd, "index.md")
		indexContent := `---
title: "Welcome to My Garden"
date: ` + time.Now().Format("2006-01-02") + `
growth: "seedling"
---

# Welcome

This is your digital garden. Start writing!

## Getting Started

1. Edit this file or create new ones with ` + "`leafpress new <name>`" + `
2. Use ` + "`[[page-name]]`" + ` to link to an existing note
3. Run ` + "`leafpress serve`" + ` to preview your garden
4. Run ` + "`leafpress build`" + ` to generate your static site
`
		if err := os.WriteFile(indexPath, []byte(indexContent), 0644); err != nil {
			return fmt.Errorf("failed to write index.md: %w", err)
		}
		fmt.Println("Created index.md")
	}

	fmt.Println("\nleafpress initialized! Run 'leafpress serve' to start the dev server.")
	return nil
}

// ignoresSiteOutput reports whether a .gitignore already lists the default
// output directory, so re-running init does not append a duplicate entry.
func ignoresSiteOutput(gitignore string) bool {
	for _, line := range strings.Split(gitignore, "\n") {
		switch strings.TrimSpace(line) {
		case "_site", "_site/", "/_site", "/_site/":
			return true
		}
	}
	return false
}
