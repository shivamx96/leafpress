package build

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shivamx96/leafpress/cli/internal/fonts"
	"github.com/shivamx96/leafpress/core/assets"
	"github.com/shivamx96/leafpress/core/config"
	"github.com/shivamx96/leafpress/core/content"
	sitegen "github.com/shivamx96/leafpress/core/site"
	"github.com/shivamx96/leafpress/core/templates"
)

// Options configures the build process
type Options struct {
	ConfigPath    string // Configuration selected for live reload. Defaults to leafpress.json.
	IncludeDrafts bool
	Verbose       bool
	Strict        bool // Refuse to publish a full build with warnings.

	// Offline disables downloading fonts. Strict builds never download
	// either, so CI cannot fetch or silently fall back.
	Offline bool
	// FontClient replaces the Google Fonts client, for tests.
	FontClient *fonts.Client
}

// Stats contains build statistics
type Stats struct {
	PageCount    int
	WarningCount int
}

// Builder handles site generation
type Builder struct {
	cfg       *config.Config
	opts      Options
	rootDir   string
	watchName string
	outputDir string
	templates *templates.Templates
	initErr   error

	// promoteHook is used by tests to force a failure after the old output has
	// been moved aside, exercising rollback of the final promotion.
	promoteHook func() error

	// declaredFonts are the theme.fonts entries of declaredFontsFor, before
	// downloaded families are added. Kept apart so repeated builds and config
	// reloads never add a downloaded family twice.
	declaredFonts    []config.FontFace
	declaredFontsFor *config.Config

	// Cached state for incremental builds
	pages          []*content.Page
	pagesByPath    map[string]*content.Page   // SourcePath -> Page
	pagesBySlug    map[string]*content.Page   // Slug -> Page
	pagesBySection map[string][]*content.Page // Section -> Pages (for fast section lookups)
	pagesByTag     map[string][]*content.Page // Canonical tag key -> pages
	linkResolver   *content.LinkResolver      // Cached link resolver
	siteData       templates.SiteData
}

// GardenRoot resolves a link used to enter the garden. Walk and WalkDir
// otherwise see the link itself and never descend into the project. Leave
// symlinks inside the tree subject to the usual scanner and asset rules.
func GardenRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return resolveGardenRoot(cwd)
}

func resolveGardenRoot(cwd string) (string, error) {
	// Only return a path WalkDir can actually descend into. On Windows a
	// junction is irregular, so EvalSymlinks alone can leave it unresolved.
	for range 64 {
		info, err := os.Lstat(cwd)
		if err != nil {
			return "", err
		}
		if info.IsDir() {
			return cwd, nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			cwd, err = filepath.EvalSymlinks(cwd)
		} else {
			// Readlink also recognizes Windows junctions, whose targets
			// are absolute. A non-link here must fail before publication.
			cwd, err = os.Readlink(cwd)
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("too many links resolving garden root %q", cwd)
}

// RootDir is the same garden path used for scanning and preview events.
func (b *Builder) RootDir() string { return b.rootDir }

// New creates a new Builder.
//
// Explicit navigation labels and paths are escaped here, at the config trust
// boundary, exactly as the embedded renderer does in resolveConfig.
func New(cfg *config.Config, opts Options) *Builder {
	cwd, err := GardenRoot()
	watchConfig := opts.ConfigPath != ""
	if !watchConfig {
		opts.ConfigPath = "leafpress.json"
	}
	if !filepath.IsAbs(opts.ConfigPath) {
		opts.ConfigPath = filepath.Join(cwd, opts.ConfigPath)
	}
	opts.ConfigPath = filepath.Clean(opts.ConfigPath)
	var watchName string
	if watchConfig {
		watchName = configEntryName(opts.ConfigPath)
	}
	sitegen.EscapeNavItems(&cfg.Navigation)
	return &Builder{
		cfg:       cfg,
		opts:      opts,
		rootDir:   cwd,
		watchName: watchName,
		outputDir: filepath.Join(cwd, cfg.Build.OutputDir),
		initErr:   err,
	}
}

const (
	outputOwnershipMarker  = ".leafpress-output"
	outputOwnershipContent = "leafpress-output-v1\n"
	outputStageInfix       = ".leafpress-stage-"
	outputBackupInfix      = ".leafpress-backup-"
)

// logTiming prints timing info in verbose mode with aligned formatting
func (b *Builder) logTiming(label string, d time.Duration) {
	if b.opts.Verbose {
		fmt.Printf("  %-16s %v\n", label, d.Round(time.Microsecond))
	}
}

// Build generates the static site
func (b *Builder) Build() (result *Stats, resultErr error) {
	stats := &Stats{}
	var t0 time.Time
	if b.initErr != nil {
		return nil, fmt.Errorf("resolve project directory: %w", b.initErr)
	}
	if b.declaredFontsFor != b.cfg {
		b.declaredFonts = slices.Clone(b.cfg.Theme.Fonts)
		b.declaredFontsFor = b.cfg
	}
	b.cfg.Theme.Fonts = slices.Clone(b.declaredFonts)
	if err := b.cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	finalOutputDir := filepath.Join(b.rootDir, b.cfg.Build.OutputDir)
	b.outputDir = finalOutputDir

	previousState := b.snapshotBuildState()
	stateCommitted := false
	defer func() {
		if !stateCommitted {
			b.restoreBuildState(previousState)
		}
	}()

	// Verify custom font files exist as regular files. Config validation
	// covers only the declaration shape; checking the filesystem is the
	// CLI's job.
	for _, face := range b.cfg.Theme.Fonts {
		fontPath := filepath.Join(b.rootDir, filepath.FromSlash(face.File))
		info, err := os.Stat(fontPath)
		switch {
		case err != nil && os.IsNotExist(err):
			return nil, fmt.Errorf("custom font %q: %s does not exist", face.Family, face.File)
		case err != nil:
			return nil, fmt.Errorf("custom font %q (%s): %w", face.Family, face.File, err)
		case !info.Mode().IsRegular():
			return nil, fmt.Errorf("custom font %q: %s is not a regular file", face.Family, face.File)
		}
	}

	// Self-host every other family by downloading it from Google Fonts into
	// the garden once. Families that stay unavailable fall back to system
	// fonts with a warning explaining why.
	fontWarnings, err := b.resolveDownloadedFonts()
	if err != nil {
		return nil, err
	}
	for _, family := range templates.UnhostedFamilies(b.cfg.Theme) {
		warning, ok := fontWarnings[family]
		if !ok {
			warning = templates.UnhostedFontWarning(family)
		}
		fmt.Printf("  warning: %s\n", warning)
		stats.WarningCount++
	}

	// Initialize templates
	t0 = time.Now()
	b.templates, err = templates.New()
	if err != nil {
		return nil, fmt.Errorf("failed to initialize templates: %w", err)
	}
	b.logTiming("templates", time.Since(t0))

	// Full builds render into a sibling staging directory and promote only after
	// every artifact succeeds. Incremental rebuilds continue writing in place.
	t0 = time.Now()
	outputTx, err := b.prepareStagedOutput()
	if err != nil {
		return nil, err
	}
	b.outputDir = filepath.Join(b.rootDir, outputTx.stagingDir)
	defer func() {
		b.outputDir = finalOutputDir
		if cleanupErr := outputTx.close(); cleanupErr != nil {
			if outputTx.committed && resultErr == nil {
				fmt.Printf("  warning: failed to fully clean output transaction: %v\n", cleanupErr)
				stats.WarningCount++
				return
			}
			result = nil
			resultErr = errors.Join(resultErr, fmt.Errorf("clean up output transaction: %w", cleanupErr))
		}
	}()
	b.logTiming("prepare", time.Since(t0))

	// Scan content
	t0 = time.Now()
	scanner := content.NewScanner(b.rootDir, b.cfg.Build.Ignore)
	// The final directory remains in place until publication. Exclude it
	// even when migrating a legacy build that has no ownership marker yet.
	destination, err := resolveDirectory(outputTx.root, outputTx.finalDir)
	if err != nil {
		return nil, fmt.Errorf("resolve output directory: %w", err)
	}
	scanner.SkipDir = func(rel string) (bool, error) {
		if isCurrentOutput(outputTx.root, rel, destination) {
			return true, nil
		}
		owned, err := isPreviousOutput(outputTx.root, rel)
		if err != nil || !owned {
			return false, err
		}
		// A hidden marker can outlive a site when a folder is repurposed.
		// Warn without parsing or publishing the possible source material.
		note, err := firstOutputNote(outputTx.root, rel)
		if err != nil {
			return false, err
		}
		if note != "" {
			fmt.Printf("  warning: skipping Markdown file %q in previous output marked by %q; move notes to a source folder\n", note, filepath.Join(rel, outputOwnershipMarker))
			stats.WarningCount++
		}
		return true, nil
	}
	pages, err := scanner.Scan()
	if err != nil {
		return nil, fmt.Errorf("failed to scan content: %w", err)
	}
	b.logTiming("scan", time.Since(t0))

	// Apply publication and draft gates before deriving routes or indexes.
	pages = filterPublishable(pages, b.cfg.Build.Publish, b.opts.IncludeDrafts)
	if err := content.ValidateOutputRoutes(pages); err != nil {
		return nil, fmt.Errorf("invalid output routes: %w", err)
	}

	if err := sitegen.ValidateEverythingRoutes(pages, b.cfg.Navigation); err != nil {
		return nil, err
	}

	// Escape page metadata before anything indexes or renders it: templates
	// are text/template, so a quote in a title or description would otherwise
	// break the og:/meta tag it lands in.
	sitegen.ApplyHomeTitle(pages, b.cfg.Site.Title)
	sitegen.EscapePageMeta(pages)

	// Build section index for O(1) lookups
	b.pagesBySection = buildSectionIndex(pages)

	// Build tag index for O(1) lookups
	b.pagesByTag = sitegen.GroupTags(pages)

	// Create link resolver once (reused for backlinks, rendering, graph)
	b.linkResolver = content.NewLinkResolver(pages)

	// Build backlinks (if enabled)
	t0 = time.Now()
	basePath := extractBasePath(b.cfg.Site.BaseURL)
	renderer := b.preparePageLinks(pages, basePath)
	b.logTiming("backlinks", time.Since(t0))

	// Render markdown to HTML
	t0 = time.Now()
	stats.WarningCount += b.renderMarkdown(pages, renderer)
	b.logTiming("markdown", time.Since(t0))

	// Generate site data. Navigation is resolved by the shared builder so the
	// CLI and renderer produce identical nav from identical config.
	siteData := sitegen.SafeSiteData(templates.SiteData{
		Everything:  b.cfg.Navigation.Everything,
		Title:       b.cfg.Site.Title,
		Description: b.cfg.Site.Description,
		Author:      b.cfg.Site.Author,
		Footer:      b.cfg.Site.Footer,
		Theme:       b.cfg.Theme,
		BaseURL:     b.cfg.Site.BaseURL,
		BasePath:    basePath,
		Image:       b.cfg.Site.Image,
		Favicon:     b.cfg.Site.Favicon,
		TOC:         b.cfg.Features.TOC,
		Graph:       b.cfg.Features.Graph,
		Search:      b.cfg.Features.Search,
		RSS:         b.cfg.Features.RSS && sitegen.HasOrigin(b.cfg.Site.BaseURL),
		Sharing:     b.cfg.Features.Sharing,
		HeadExtra:   b.cfg.Site.HeadExtra,
	})
	// Nav is assembled after escaping: its parts are already-escaped config
	// items and page titles, and BasePath must stay a usable URL prefix.
	siteData.Nav = sitegen.BuildNavigation(pages, b.cfg.Navigation)
	clientScriptPath, clientScript, err := b.templates.ClientScriptAsset(siteData)
	if err != nil {
		return nil, fmt.Errorf("failed to generate client script: %w", err)
	}
	clientScriptOutput := filepath.Join(b.outputDir, filepath.FromSlash(clientScriptPath))
	if err := os.MkdirAll(filepath.Dir(clientScriptOutput), 0755); err != nil {
		return nil, fmt.Errorf("create client script directory: %w", err)
	}
	if err := os.WriteFile(clientScriptOutput, []byte(clientScript), 0644); err != nil {
		return nil, fmt.Errorf("write client script: %w", err)
	}
	siteData.ClientScriptPath = clientScriptPath

	// Cache state for incremental builds
	b.pages = pages
	b.siteData = siteData
	b.pagesByPath = make(map[string]*content.Page)
	b.pagesBySlug = make(map[string]*content.Page)
	for _, page := range pages {
		b.pagesByPath[page.SourcePath] = page
		b.pagesBySlug[page.Slug] = page
	}

	// Render pages in parallel
	t0 = time.Now()
	stats.PageCount = len(pages)
	numWorkers := runtime.NumCPU()
	if numWorkers > len(pages) {
		numWorkers = len(pages)
	}
	if numWorkers < 1 {
		numWorkers = 1
	}

	pageChan := make(chan *content.Page, len(pages))
	errChan := make(chan error, len(pages))
	var wg sync.WaitGroup

	// Start workers
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for page := range pageChan {
				var err error
				if page.IsIndex {
					err = b.renderSectionIndex(page, pages, siteData)
				} else {
					err = b.renderPage(page, siteData)
				}
				if err != nil {
					errChan <- fmt.Errorf("failed to render %s: %w", page.SourcePath, err)
				}
			}
		}()
	}

	// Send pages to workers
	for _, page := range pages {
		pageChan <- page
	}
	close(pageChan)

	// Wait for workers to finish
	wg.Wait()
	close(errChan)

	// Check for errors
	for err := range errChan {
		return nil, err
	}
	b.logTiming("render", time.Since(t0))

	// Generate auto-indexes for directories without _index.md
	t0 = time.Now()
	if err := b.generateAutoIndexes(pages, siteData); err != nil {
		return nil, fmt.Errorf("failed to generate auto indexes: %w", err)
	}
	b.logTiming("auto-indexes", time.Since(t0))

	if err := b.generateEverything(pages, siteData); err != nil {
		return nil, err
	}

	// Generate tag pages
	t0 = time.Now()
	if err := b.generateTagPages(pages, siteData); err != nil {
		return nil, fmt.Errorf("failed to generate tag pages: %w", err)
	}
	b.logTiming("tags", time.Since(t0))

	// Copy static files
	t0 = time.Now()
	if err := b.copyStatic(); err != nil {
		return nil, fmt.Errorf("failed to copy static files: %w", err)
	}
	b.logTiming("static", time.Since(t0))

	// Generate CSS
	t0 = time.Now()
	if err := b.generateCSS(); err != nil {
		return nil, fmt.Errorf("failed to generate CSS: %w", err)
	}
	b.logTiming("css", time.Since(t0))

	// Copy favicons
	t0 = time.Now()
	if err := b.copyFavicons(); err != nil {
		return nil, fmt.Errorf("failed to copy favicons: %w", err)
	}
	b.logTiming("favicons", time.Since(t0))

	// Materialize theme fonts and content-optional built-ins (e.g. Mermaid)
	t0 = time.Now()
	if err := b.materializeRequiredBuiltins(pages); err != nil {
		return nil, fmt.Errorf("failed to materialize built-in assets: %w", err)
	}
	b.logTiming("fonts", time.Since(t0))

	// graph.json is optional; search-index.json is always emitted so link
	// previews work when the search UI is disabled (cfg.Search only gates UI).
	t0 = time.Now()
	if err := b.generateJSONFiles(pages, b.cfg.Features.Graph, true); err != nil {
		return nil, fmt.Errorf("failed to generate JSON files: %w", err)
	}
	b.logTiming("json", time.Since(t0))

	// Generate robots.txt
	t0 = time.Now()
	if err := b.generateRobotsTxt(); err != nil {
		return nil, fmt.Errorf("failed to generate robots.txt: %w", err)
	}
	b.logTiming("robots.txt", time.Since(t0))

	// Generate sitemap.xml (requires an absolute origin).
	t0 = time.Now()
	if sitegen.HasOrigin(b.cfg.Site.BaseURL) {
		if err := b.generateSitemap(pages); err != nil {
			return nil, fmt.Errorf("failed to generate sitemap.xml: %w", err)
		}
	}
	b.logTiming("sitemap", time.Since(t0))

	// Generate 404.html
	t0 = time.Now()
	if err := b.generate404(siteData); err != nil {
		return nil, fmt.Errorf("failed to generate 404.html: %w", err)
	}
	b.logTiming("404", time.Since(t0))

	// Generate RSS feed (requires an absolute origin for item links).
	t0 = time.Now()
	if siteData.RSS {
		if err := b.generateRSS(pages, siteData); err != nil {
			return nil, fmt.Errorf("failed to generate RSS feed: %w", err)
		}
	}
	b.logTiming("rss", time.Since(t0))

	// Check before promotion so strict failures preserve the last good output.
	if b.opts.Strict && stats.WarningCount > 0 {
		return nil, fmt.Errorf("strict build failed with %d warning(s); output was not published", stats.WarningCount)
	}
	t0 = time.Now()
	if err := outputTx.commit(b.promoteHook); err != nil {
		stateCommitted = outputTx.committed
		return nil, fmt.Errorf("failed to publish staged output: %w", err)
	}
	b.logTiming("publish", time.Since(t0))
	stateCommitted = true

	return stats, nil
}

type buildState struct {
	pages          []*content.Page
	pagesByPath    map[string]*content.Page
	pagesBySlug    map[string]*content.Page
	pagesBySection map[string][]*content.Page
	pagesByTag     map[string][]*content.Page
	linkResolver   *content.LinkResolver
	siteData       templates.SiteData
}

func (b *Builder) snapshotBuildState() buildState {
	return buildState{
		pages:          b.pages,
		pagesByPath:    b.pagesByPath,
		pagesBySlug:    b.pagesBySlug,
		pagesBySection: b.pagesBySection,
		pagesByTag:     b.pagesByTag,
		linkResolver:   b.linkResolver,
		siteData:       b.siteData,
	}
}

func (b *Builder) restoreBuildState(state buildState) {
	b.pages = state.pages
	b.pagesByPath = state.pagesByPath
	b.pagesBySlug = state.pagesBySlug
	b.pagesBySection = state.pagesBySection
	b.pagesByTag = state.pagesByTag
	b.linkResolver = state.linkResolver
	b.siteData = state.siteData
}

type outputTransaction struct {
	root        *os.Root
	finalDir    string
	stagingDir  string
	backupDir   string
	finalExists bool
	committed   bool
	closed      bool
}

func (b *Builder) prepareStagedOutput() (*outputTransaction, error) {
	root, err := os.OpenRoot(b.rootDir)
	if err != nil {
		return nil, fmt.Errorf("open project directory: %w", err)
	}

	outputDir := b.cfg.Build.OutputDir
	exists, err := inspectOutputDirectory(root, outputDir)
	if err != nil {
		root.Close()
		return nil, err
	}

	parentDir := filepath.Dir(outputDir)
	if err := root.MkdirAll(parentDir, 0755); err != nil {
		root.Close()
		return nil, fmt.Errorf("create output parent directory %q: %w", parentDir, err)
	}
	stagingDir, err := createManagedSibling(root, outputDir, outputStageInfix)
	if err != nil {
		root.Close()
		return nil, fmt.Errorf("create staging directory: %w", err)
	}

	return &outputTransaction{
		root:        root,
		finalDir:    outputDir,
		stagingDir:  stagingDir,
		finalExists: exists,
	}, nil
}

func (tx *outputTransaction) commit(promoteHook func() error) error {
	if tx.finalExists {
		if err := checkOutputNotes(tx.root, tx.finalDir); err != nil {
			return err
		}
		backupDir, err := unusedManagedSibling(tx.root, tx.finalDir, outputBackupInfix)
		if err != nil {
			return fmt.Errorf("reserve backup path: %w", err)
		}
		if err := tx.root.Rename(tx.finalDir, backupDir); err != nil {
			return fmt.Errorf("move current output to backup: %w", err)
		}
		tx.backupDir = backupDir
	}

	if promoteHook != nil {
		if err := promoteHook(); err != nil {
			return tx.rollback(fmt.Errorf("promotion hook: %w", err))
		}
	}
	if err := tx.root.Rename(tx.stagingDir, tx.finalDir); err != nil {
		return tx.rollback(fmt.Errorf("promote staging directory: %w", err))
	}
	tx.stagingDir = ""
	tx.committed = true
	return nil
}

func (tx *outputTransaction) rollback(cause error) error {
	if tx.backupDir == "" {
		return cause
	}
	if err := tx.root.Rename(tx.backupDir, tx.finalDir); err != nil {
		return errors.Join(cause, fmt.Errorf("restore previous output from %q: %w", tx.backupDir, err))
	}
	tx.backupDir = ""
	return cause
}

func (tx *outputTransaction) close() error {
	if tx.closed {
		return nil
	}
	tx.closed = true

	var cleanupErr error
	if tx.stagingDir != "" {
		if err := tx.root.RemoveAll(tx.stagingDir); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove staging directory %q: %w", tx.stagingDir, err))
		}
	}
	if tx.backupDir != "" {
		if tx.committed {
			if err := tx.root.RemoveAll(tx.backupDir); err != nil {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove output backup %q: %w", tx.backupDir, err))
			}
		} else {
			if _, err := tx.root.Lstat(tx.finalDir); os.IsNotExist(err) {
				if err := tx.root.Rename(tx.backupDir, tx.finalDir); err != nil {
					cleanupErr = errors.Join(cleanupErr, fmt.Errorf("restore output backup %q: %w", tx.backupDir, err))
				}
			} else if err != nil {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("inspect output during rollback: %w", err))
			} else {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("output backup retained at %q after failed rollback", tx.backupDir))
			}
		}
	}
	cleanupErr = errors.Join(cleanupErr, tx.root.Close())
	return cleanupErr
}

func createManagedSibling(root *os.Root, outputDir, infix string) (string, error) {
	for range 32 {
		candidate, err := managedSiblingCandidate(outputDir, infix)
		if err != nil {
			return "", err
		}
		if err := root.Mkdir(candidate, 0755); err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", err
		}
		marker := filepath.Join(candidate, outputOwnershipMarker)
		if err := root.WriteFile(marker, []byte(outputOwnershipContent), 0644); err != nil {
			_ = root.RemoveAll(candidate)
			return "", err
		}
		return candidate, nil
	}
	return "", fmt.Errorf("could not allocate a unique managed directory")
}

func unusedManagedSibling(root *os.Root, outputDir, infix string) (string, error) {
	for range 32 {
		candidate, err := managedSiblingCandidate(outputDir, infix)
		if err != nil {
			return "", err
		}
		if _, err := root.Lstat(candidate); os.IsNotExist(err) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("could not allocate a unique managed path")
}

func managedSiblingCandidate(outputDir, infix string) (string, error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	name := "." + filepath.Base(outputDir) + infix + hex.EncodeToString(random)
	return filepath.Join(filepath.Dir(outputDir), name), nil
}

func inspectOutputDirectory(root *os.Root, outputDir string) (bool, error) {
	info, err := root.Lstat(outputDir)
	switch {
	case err == nil:
		if !info.IsDir() {
			return false, fmt.Errorf("refusing to use output directory %q: it is not a directory", outputDir)
		}
		owned, err := outputDirectoryOwned(root, outputDir)
		if err != nil {
			return false, fmt.Errorf("inspect output directory %q: %w", outputDir, err)
		}
		if !owned {
			empty, err := outputDirectoryEmpty(root, outputDir)
			if err != nil {
				return false, fmt.Errorf("inspect output directory %q: %w", outputDir, err)
			}
			legacy := filepath.Clean(outputDir) == "_site" || legacyLeafpressOutput(root, outputDir)
			if !empty && !legacy {
				return false, fmt.Errorf("refusing to use existing output directory %q because leafpress does not own it; choose an empty directory or remove it manually", outputDir)
			}
		}
		return true, nil
	case os.IsNotExist(err):
		return false, nil
	default:
		return false, fmt.Errorf("inspect output directory %q: %w", outputDir, err)
	}
}

var errInvalidOutputMarker = errors.New("ownership marker is not a regular file")

func outputDirectoryOwned(root *os.Root, outputDir string) (bool, error) {
	marker := filepath.Join(outputDir, outputOwnershipMarker)
	info, err := root.Lstat(marker)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errInvalidOutputMarker
	}
	if info.Size() != int64(len(outputOwnershipContent)) {
		return false, nil
	}
	data, err := root.ReadFile(marker)
	if err != nil {
		return false, err
	}
	return string(data) == outputOwnershipContent, nil
}

func outputDirectoryEmpty(root *os.Root, outputDir string) (bool, error) {
	dir, err := root.Open(outputDir)
	if err != nil {
		return false, err
	}
	defer dir.Close()
	_, err = dir.ReadDir(1)
	if err == io.EOF {
		return true, nil
	}
	return false, err
}

func legacyLeafpressOutput(root *os.Root, outputDir string) bool {
	index, err := root.Stat(filepath.Join(outputDir, "index.html"))
	if err != nil || !index.Mode().IsRegular() {
		return false
	}
	assetsDir, err := root.Stat(filepath.Join(outputDir, "static", "leafpress"))
	return err == nil && assetsDir.IsDir()
}

// ChangeType represents the type of file change
type ChangeType int

const (
	ChangeModify ChangeType = iota
	ChangeCreate
	ChangeDelete
	ChangeRename
)

func (b *Builder) preparePageLinks(pages []*content.Page, basePath string) *content.Renderer {
	renderer := content.NewRendererWithOptions(b.linkResolver, content.RendererOptions{
		BasePath: basePath, Wikilinks: b.cfg.Features.Wikilinks, Subscript: b.cfg.Features.Subscript,
	})
	sitegen.PreparePageLinks(pages, b.linkResolver, b.cfg.Features, renderer)
	return renderer
}

// renderMarkdown reports the same diagnostics for initial builds, edits,
// and notes whose links stop resolving when another page disappears.
func (b *Builder) renderMarkdown(pages []*content.Page, renderer *content.Renderer) int {
	warnings := renderer.RenderPages(pages)
	pinSEODescriptions(pages)
	if b.opts.Verbose || b.opts.Strict {
		for _, warning := range warnings {
			fmt.Printf("  warning: %s\n", warning)
		}
	}
	return len(warnings)
}

// IncrementalStats contains incremental build statistics
type IncrementalStats struct {
	PagesRebuilt   int
	TagsRebuilt    int
	WarningCount   int
	FullRebuild    bool
	ReloadedConfig *config.Config // Set only after successfully publishing a config change.
}

// ConfigPath is the absolute path shared by the watcher and the builder.
func (b *Builder) ConfigPath() string { return b.opts.ConfigPath }

// RebuildIncremental performs an incremental rebuild based on changed file
func (b *Builder) RebuildIncremental(changedPath string, changeType ChangeType) (*IncrementalStats, error) {
	stats := &IncrementalStats{}
	var t0 time.Time

	if !filepath.IsAbs(changedPath) {
		changedPath = filepath.Join(b.rootDir, changedPath)
	}
	if b.IsConfigPath(filepath.Clean(changedPath)) {
		// A missing config during an editor save must not reset publication
		// rules to defaults. Keep the last successful build until it returns.
		data, err := os.ReadFile(b.ConfigPath())
		if err != nil {
			return nil, fmt.Errorf("failed to reload config: %w", err)
		}
		cfg, err := config.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("failed to reload config %q: %w", b.ConfigPath(), err)
		}
		next := New(cfg, b.opts)
		full, err := next.Build()
		if err != nil {
			return nil, err
		}
		*b = *next
		stats.ReloadedConfig = cfg
		stats.WarningCount = full.WarningCount
		stats.FullRebuild = true
		return stats, nil
	}

	// Filter generated files before even a rename can trigger a full build.
	relPath, err := filepath.Rel(b.rootDir, changedPath)
	if err != nil || !filepath.IsLocal(relPath) {
		return stats, nil
	}
	isStaticFile := strings.HasPrefix(filepath.ToSlash(relPath), "static/")
	if !isStaticFile {
		output, err := b.IsOutputPath(filepath.Dir(relPath))
		if err != nil {
			return nil, err
		}
		if output {
			return stats, nil
		}
	}

	// A rename event only gives us the old path. Rescan both sides together
	// so a moved note can retain its slug without colliding with its old entry.
	if b.pages == nil || changeType == ChangeRename {
		full, err := b.Build()
		if err != nil {
			return nil, err
		}
		stats.WarningCount = full.WarningCount
		stats.FullRebuild = true
		return stats, nil
	}

	if isStaticFile {
		t0 = time.Now()
		if changeType == ChangeDelete {
			staticRel, err := filepath.Rel("static", relPath)
			if err != nil || staticRel == "." || staticRel == ".." || strings.HasPrefix(staticRel, ".."+string(filepath.Separator)) {
				return nil, fmt.Errorf("invalid static path %q", relPath)
			}
			if err := os.RemoveAll(filepath.Join(b.outputDir, "static", staticRel)); err != nil {
				return nil, fmt.Errorf("failed to remove deleted static output: %w", err)
			}
		} else {
			if err := b.copyStatic(); err != nil {
				return nil, err
			}
		}
		b.logTiming("static", time.Since(t0))
		return stats, nil
	}

	// Check if it's a CSS file
	if relPath == "style.css" {
		t0 = time.Now()
		if err := b.generateCSS(); err != nil {
			return nil, err
		}
		b.logTiming("css", time.Since(t0))
		return stats, nil
	}

	// Handle markdown file changes
	if filepath.Ext(relPath) == ".md" {
		return b.rebuildMarkdownFile(relPath, changeType)
	}

	return stats, nil
}

// rebuildMarkdownFile handles incremental rebuild for a markdown file change
func (b *Builder) rebuildMarkdownFile(relPath string, changeType ChangeType) (*IncrementalStats, error) {
	stats := &IncrementalStats{}
	var t0 time.Time

	// For deletions, remove the output file and rebuild affected pages
	if changeType == ChangeDelete {
		return b.handleDeletedFile(relPath)
	}

	// Skip files the full scan would have ignored, using the same matcher.
	ignore, err := content.NewIgnoreMatcher(b.cfg.Build.Ignore)
	if err != nil {
		return nil, err
	}
	if ignore.Match(relPath) {
		return stats, nil
	}

	// Parse only the changed file (not full scan)
	t0 = time.Now()
	changedPage, err := content.ParseSingleFile(b.rootDir, relPath)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", relPath, err)
	}
	// Freshly parsed metadata is raw; the cached pages around it are already
	// escaped. Escape here so an incremental rebuild matches a full build.
	sitegen.ApplyHomeTitle([]*content.Page{changedPage}, b.cfg.Site.Title)
	sitegen.EscapePageMeta([]*content.Page{changedPage})

	// Remove previously published output when either publication gate closes.
	if !content.Publishable(changedPage, b.cfg.Build.Publish, b.opts.IncludeDrafts) {
		if oldPage := b.pagesByPath[relPath]; oldPage != nil {
			return b.handleDeletedFile(relPath)
		}
		return stats, nil
	}
	b.logTiming("parse", time.Since(t0))

	// Match the scanner's filepath.WalkDir order. Each directory is visited
	// before its next sibling, so compare path components, not whole paths.
	// Keep the cached slice untouched until the new routes pass validation.
	oldPage := b.pagesByPath[relPath]
	parts := strings.Split(relPath, string(filepath.Separator))
	i, found := slices.BinarySearchFunc(b.pages, parts, func(page *content.Page, target []string) int {
		return slices.Compare(strings.Split(page.SourcePath, string(filepath.Separator)), target)
	})
	candidatePages := make([]*content.Page, len(b.pages), len(b.pages)+1)
	copy(candidatePages, b.pages)
	if found {
		candidatePages[i] = changedPage
	} else {
		candidatePages = slices.Insert(candidatePages, i, changedPage)
	}
	if err := sitegen.ValidateEverythingRoutes(candidatePages, b.cfg.Navigation); err != nil {
		return nil, err
	}
	if err := content.ValidateOutputRoutes(candidatePages); err != nil {
		return nil, fmt.Errorf("invalid output routes after changing %s: %w", relPath, err)
	}
	oldBacklinks := backlinkSources(b.pages)

	// Update the pages cache with the new/changed page
	if oldPage != nil {
		// Remove old slug mapping if slug changed
		if oldPage.Slug != changedPage.Slug {
			delete(b.pagesBySlug, oldPage.Slug)
		}
		if oldPage.OutputPath != changedPage.OutputPath {
			oldOutput := filepath.Join(b.outputDir, oldPage.OutputPath)
			_ = os.Remove(oldOutput)
			_ = os.Remove(filepath.Dir(oldOutput))
		}
	}
	b.pages = candidatePages
	b.pagesByPath[relPath] = changedPage
	b.pagesBySlug[changedPage.Slug] = changedPage
	b.pagesBySection = buildSectionIndex(b.pages)
	navChanged := b.refreshNavigation()

	// Determine what needs rebuilding
	pagesToRebuild := make(map[string]*content.Page)
	sectionsToRebuild := make(map[string]bool)

	pagesToRebuild[changedPage.SourcePath] = changedPage

	// Get section for this page
	sectionSlug := listingSection(changedPage)
	addSectionAncestors(sectionsToRebuild, sectionSlug)

	if oldPage != nil {
		addSectionAncestors(sectionsToRebuild, listingSection(oldPage))
	}

	// Update the cached resolver with current pages
	b.linkResolver = content.NewLinkResolver(b.pages)

	// Rebuild backlinks with updated page set and fresh resolver
	t0 = time.Now()
	renderer := b.preparePageLinks(b.pages, b.siteData.BasePath)
	b.logTiming("backlinks", time.Since(t0))

	// Backlinks are rendered on target pages. Include every page whose
	// backlink set changed, covering both added and removed outgoing links.
	addBacklinkChanges(pagesToRebuild, b.pages, oldBacklinks)
	// A heading can change without changing the page title or slug.
	addAllPages(pagesToRebuild, b.linkResolver.HeadingReferrers(changedPage))
	// A section intro or description can change without a title or route change.
	if changedPage.IsIndex {
		for _, p := range b.pages {
			if p.SectionPreviews[changedPage.Slug] != nil {
				pagesToRebuild[p.SourcePath] = p
			}
		}
	}

	// Creating a page or changing a title/slug can change how wikilinks from
	// any source resolve. Automatic navigation is also embedded in every page.
	// These relatively uncommon changes therefore invalidate all page HTML.
	resolverChanged := oldPage == nil || oldPage.Title != changedPage.Title || oldPage.Slug != changedPage.Slug
	if resolverChanged || navChanged {
		addAllPages(pagesToRebuild, b.pages)
	}
	if navChanged {
		for section := range b.pagesBySection {
			sectionsToRebuild[section] = true
		}
	}

	// Render markdown for pages that need rebuilding
	t0 = time.Now()
	var pagesToRender []*content.Page
	for _, page := range b.pages {
		if pagesToRebuild[page.SourcePath] != nil {
			pagesToRender = append(pagesToRender, page)
		}
	}
	stats.WarningCount = b.renderMarkdown(pagesToRender, renderer)
	b.logTiming("markdown", time.Since(t0))

	// Render the affected pages
	t0 = time.Now()
	for _, page := range pagesToRender {
		if page.IsIndex {
			if err := b.renderSectionIndex(page, b.pages, b.siteData); err != nil {
				return nil, err
			}
		} else {
			if err := b.renderPage(page, b.siteData); err != nil {
				return nil, err
			}
		}
		stats.PagesRebuilt++
	}
	b.logTiming("render", time.Since(t0))

	// Rebuild section listings after the cached section index has been refreshed.
	for sectionSlug := range sectionsToRebuild {
		t0 = time.Now()
		if err := b.rebuildSectionListing(sectionSlug); err != nil {
			return nil, err
		}
		b.logTiming("auto-index", time.Since(t0))
	}

	tagsToRebuild := b.affectedTags(navChanged, oldPage, changedPage)
	if len(tagsToRebuild) > 0 {
		t0 = time.Now()
		if err := b.rebuildTagPages(tagsToRebuild, b.pages); err != nil {
			return nil, err
		}
		stats.TagsRebuilt = len(tagsToRebuild)
		b.logTiming("tags", time.Since(t0))
	}

	// Refresh every content-derived global artifact.
	t0 = time.Now()
	if err := b.refreshIncrementalContentArtifacts(); err != nil {
		return nil, err
	}
	b.logTiming("artifacts", time.Since(t0))

	return stats, nil
}

// handleDeletedFile handles removal of a markdown file
func (b *Builder) handleDeletedFile(relPath string) (*IncrementalStats, error) {
	stats := &IncrementalStats{}

	oldPage := b.pagesByPath[relPath]
	if oldPage == nil {
		return stats, nil // File wasn't tracked
	}

	// Remove the output HTML file
	outPath := filepath.Join(b.outputDir, oldPage.OutputPath)
	os.Remove(outPath)
	// Also try to remove the parent directory if empty
	os.Remove(filepath.Dir(outPath))

	// Remove from cached state
	delete(b.pagesByPath, relPath)
	delete(b.pagesBySlug, oldPage.Slug)

	// Filter out the deleted page from pages slice
	newPages := make([]*content.Page, 0, len(b.pages)-1)
	for _, p := range b.pages {
		if p.SourcePath != relPath {
			newPages = append(newPages, p)
		}
	}
	b.pages = newPages
	b.pagesBySection = buildSectionIndex(b.pages)
	navChanged := b.refreshNavigation()

	// Update resolver and rebuild backlinks
	b.linkResolver = content.NewLinkResolver(b.pages)
	renderer := b.preparePageLinks(b.pages, b.siteData.BasePath)

	// Removing a page can break any title/slug alias and changes automatic
	// navigation. Re-render all remaining pages with the new resolver.
	stats.WarningCount = b.renderMarkdown(b.pages, renderer)
	for _, page := range b.pages {
		if page.IsIndex {
			if err := b.renderSectionIndex(page, b.pages, b.siteData); err != nil {
				return nil, err
			}
		} else {
			if err := b.renderPage(page, b.siteData); err != nil {
				return nil, err
			}
		}
		stats.PagesRebuilt++
	}

	tagsToRebuild := b.affectedTags(navChanged, oldPage)
	if len(tagsToRebuild) > 0 {
		if err := b.rebuildTagPages(tagsToRebuild, b.pages); err != nil {
			return nil, err
		}
		stats.TagsRebuilt = len(tagsToRebuild)
	}

	// Rebuild section index
	sectionsToRebuild := make(map[string]bool)
	addSectionAncestors(sectionsToRebuild, listingSection(oldPage))
	// Every generated section also embeds the navigation changed by deletion.
	for section := range b.pagesBySection {
		sectionsToRebuild[section] = true
	}
	for section := range sectionsToRebuild {
		if err := b.rebuildSectionListing(section); err != nil {
			return nil, err
		}
	}

	// Refresh every content-derived global artifact.
	if err := b.refreshIncrementalContentArtifacts(); err != nil {
		return nil, err
	}

	return stats, nil
}

func (b *Builder) refreshNavigation() bool {
	nav := sitegen.BuildNavigation(b.pages, b.cfg.Navigation)
	changed := !slices.Equal(b.siteData.Nav, nav)
	b.siteData.Nav = nav
	return changed
}

func (b *Builder) affectedTags(navChanged bool, pages ...*content.Page) map[string]bool {
	tags := make(map[string]bool)
	// Every existing tag page embeds the navigation. Rebuilding any tag
	// also refreshes the tag index.
	if navChanged {
		for tag := range b.pagesByTag {
			tags[tag] = true
		}
	}
	// Include both old and new memberships for metadata edits, newly
	// introduced tags and listings that need to be removed.
	for _, page := range pages {
		if page == nil {
			continue
		}
		for _, tag := range page.Tags {
			tags[content.TagKey(tag)] = true
		}
	}
	return tags
}

func addSectionAncestors(sections map[string]bool, section string) {
	for {
		sections[section] = true
		if section == "" {
			return
		}
		section = path.Dir(section)
		if section == "." {
			section = ""
		}
	}
}

func listingSection(page *content.Page) string {
	if page.IsIndex {
		return page.Slug
	}
	section := path.Dir(page.Slug)
	if section == "." {
		return ""
	}
	return section
}

func addAllPages(dst map[string]*content.Page, pages []*content.Page) {
	for _, page := range pages {
		dst[page.SourcePath] = page
	}
}

// backlinkSources snapshots backlink identity without retaining mutable Page
// slices. BuildBacklinks replaces those slices in place during an incremental
// rebuild, so comparing the Page values themselves would compare new state to
// new state.
func backlinkSources(pages []*content.Page) map[string]map[string]bool {
	result := make(map[string]map[string]bool, len(pages))
	for _, page := range pages {
		sources := make(map[string]bool, len(page.Backlinks))
		for _, backlink := range page.Backlinks {
			sources[backlink.SourcePath] = true
		}
		result[page.SourcePath] = sources
	}
	return result
}

func addBacklinkChanges(dst map[string]*content.Page, pages []*content.Page, old map[string]map[string]bool) {
	for _, page := range pages {
		before := old[page.SourcePath]
		after := make(map[string]bool, len(page.Backlinks))
		for _, backlink := range page.Backlinks {
			after[backlink.SourcePath] = true
		}
		if !mapsEqual(before, after) {
			dst[page.SourcePath] = page
		}
	}
}

func mapsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if !b[key] {
			return false
		}
	}
	return true
}

func (b *Builder) rebuildSectionListing(sectionSlug string) error {
	for _, page := range b.pages {
		if page.IsIndex && page.Slug == sectionSlug {
			return b.renderSectionIndex(page, b.pages, b.siteData)
		}
	}

	// Root has no generated listing without a hand-authored index.
	if sectionSlug == "" {
		return nil
	}
	if len(b.pagesBySection[sectionSlug]) == 0 {
		outPath := filepath.Join(b.outputDir, sectionSlug, "index.html")
		_ = os.Remove(outPath)
		_ = os.Remove(filepath.Join(filepath.Dir(outPath), "feed.xml"))
		_ = os.Remove(filepath.Dir(outPath))
		return nil
	}
	return b.rebuildAutoIndex(sectionSlug, b.pages)
}

// rebuildAutoIndex rebuilds a single auto-generated index
func (b *Builder) rebuildAutoIndex(sectionSlug string, pages []*content.Page) error {
	sectionPages := b.getSectionPagesFromIndex(sectionSlug)
	sortPages(sectionPages, "date")

	outPath := filepath.Join(b.outputDir, sectionSlug, "index.html")
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return err
	}

	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	data := templates.IndexData{
		Site:        b.siteData,
		Title:       sitegen.SectionTitle(sectionSlug, pages),
		Pages:       sectionPages,
		ShowList:    true,
		CurrentPath: "/" + sectionSlug + "/",
	}

	return b.templates.RenderIndex(f, data)
}

// rebuildTagPages rebuilds specific tag pages
func (b *Builder) rebuildTagPages(tags map[string]bool, pages []*content.Page) error {
	// Rebuild the tag index (pages may have changed)
	b.pagesByTag = sitegen.GroupTags(pages)

	tagsDir := filepath.Join(b.outputDir, "tags")
	if len(b.pagesByTag) == 0 {
		return os.RemoveAll(tagsDir)
	}

	for tag := range tags {
		tagDir := filepath.Join(tagsDir, tag)
		pagesForTag := b.pagesByTag[tag]

		if len(pagesForTag) == 0 {
			// Tag no longer has any pages, remove it
			os.RemoveAll(tagDir)
			continue
		}

		sortPages(pagesForTag, "date")

		if err := os.MkdirAll(tagDir, 0755); err != nil {
			return err
		}

		tagPath := filepath.Join(tagDir, "index.html")
		f, err := os.Create(tagPath)
		if err != nil {
			return err
		}

		if err := b.templates.RenderTagPage(f, templates.TagPageData{
			Site:        b.siteData,
			Tag:         tag,
			Pages:       pagesForTag,
			CurrentPath: "/tags/" + tag + "/",
		}); err != nil {
			f.Close()
			return err
		}
		f.Close()
	}

	// Rebuild tag index using cached pagesByTag
	var allTags []templates.TagInfo
	for tag, taggedPages := range b.pagesByTag {
		allTags = append(allTags, templates.TagInfo{
			Name:  tag,
			Count: len(taggedPages),
		})
	}
	sort.Slice(allTags, func(i, j int) bool {
		return allTags[i].Name < allTags[j].Name
	})

	if err := os.MkdirAll(tagsDir, 0755); err != nil {
		return err
	}

	indexPath := filepath.Join(tagsDir, "index.html")
	f, err := os.Create(indexPath)
	if err != nil {
		return err
	}
	defer f.Close()

	return b.templates.RenderTagIndex(f, templates.TagIndexData{
		Site:        b.siteData,
		Tags:        allTags,
		CurrentPath: "/tags/",
	})
}

// renderPage renders a single content page
func (b *Builder) renderPage(page *content.Page, siteData templates.SiteData) error {
	outPath := filepath.Join(b.outputDir, page.OutputPath)

	if b.opts.Verbose {
		fmt.Printf("  writing: %s\n", outPath)
	}

	// Create parent directories
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return err
	}

	// Create output file
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	showTOC := siteData.TOC
	if page.TOC != nil {
		showTOC = *page.TOC
	}
	htmlContent, toc := templates.PrepareHeadings(page.HTMLContent, showTOC)

	// Render template
	data := templates.PageData{
		Site:        siteData,
		Page:        page,
		Content:     htmlContent,
		TOC:         toc,
		CurrentPath: page.Permalink,
	}

	return b.templates.RenderPage(f, data)
}

// renderSectionIndex renders a section index page
func (b *Builder) renderSectionIndex(indexPage *content.Page, allPages []*content.Page, siteData templates.SiteData) error {
	// Get pages in this section
	sectionPages := b.getSectionPagesFromIndex(indexPage.Slug)

	// Sort pages
	sortPages(sectionPages, indexPage.SectionSort)

	outPath := filepath.Join(b.outputDir, indexPage.OutputPath)

	// Create parent directories
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return err
	}

	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()

	// Determine if we should show the list (default true if not specified)
	showList := true
	if indexPage.ShowList != nil {
		showList = *indexPage.ShowList
	}

	currentPath := "/" + indexPage.Slug
	if currentPath != "/" {
		currentPath += "/"
	}
	data := templates.IndexData{
		Site:        siteData,
		Page:        indexPage,
		Title:       indexPage.Title,
		Pages:       sectionPages,
		Intro:       indexPage.HTMLContent,
		ShowList:    showList,
		CurrentPath: currentPath,
	}

	return b.templates.RenderIndex(f, data)
}

// generateAutoIndexes creates index pages for directories without _index.md
func (b *Builder) generateAutoIndexes(pages []*content.Page, siteData templates.SiteData) error {
	children, indexes := sitegen.GroupSections(pages)
	var dirsToIndex []string
	for dir := range children {
		if dir != "" && indexes[dir] == nil {
			dirsToIndex = append(dirsToIndex, dir)
		}
	}

	if len(dirsToIndex) == 0 {
		return nil
	}

	// Generate indexes in parallel
	numWorkers := runtime.NumCPU()
	if numWorkers > len(dirsToIndex) {
		numWorkers = len(dirsToIndex)
	}
	if numWorkers < 1 {
		numWorkers = 1
	}

	dirChan := make(chan string, len(dirsToIndex))
	errChan := make(chan error, len(dirsToIndex))
	var wg sync.WaitGroup

	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for dir := range dirChan {
				sectionPages := b.getSectionPagesFromIndex(dir)
				sortPages(sectionPages, "date")

				outPath := filepath.Join(b.outputDir, dir, "index.html")
				if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
					errChan <- err
					continue
				}

				f, err := os.Create(outPath)
				if err != nil {
					errChan <- err
					continue
				}

				// Title the section from its folder name as written, as
				// automatic navigation does.
				data := templates.IndexData{
					Site:        siteData,
					Title:       sitegen.SectionTitle(dir, pages),
					Pages:       sectionPages,
					ShowList:    true,
					CurrentPath: "/" + dir + "/",
				}

				if err := b.templates.RenderIndex(f, data); err != nil {
					f.Close()
					errChan <- err
					continue
				}
				f.Close()
			}
		}()
	}

	for _, dir := range dirsToIndex {
		dirChan <- dir
	}
	close(dirChan)

	wg.Wait()
	close(errChan)

	for err := range errChan {
		return err
	}

	return nil
}

// generateTagPages creates tag index and individual tag pages
func (b *Builder) generateTagPages(pages []*content.Page, siteData templates.SiteData) error {
	// Use cached tag index (already built during Build)
	tagPages := b.pagesByTag
	if tagPages == nil {
		// Fallback: build tag index if not cached
		tagPages = sitegen.GroupTags(pages)
	}

	if len(tagPages) == 0 {
		return nil
	}

	// Create tags directory
	tagsDir := filepath.Join(b.outputDir, "tags")
	if err := os.MkdirAll(tagsDir, 0755); err != nil {
		return err
	}

	// Generate tag index
	var tags []templates.TagInfo
	for tag, pages := range tagPages {
		tags = append(tags, templates.TagInfo{
			Name:  tag,
			Count: len(pages),
		})
	}
	sort.Slice(tags, func(i, j int) bool {
		return tags[i].Name < tags[j].Name
	})

	indexPath := filepath.Join(tagsDir, "index.html")
	f, err := os.Create(indexPath)
	if err != nil {
		return err
	}

	if err := b.templates.RenderTagIndex(f, templates.TagIndexData{
		Site:        siteData,
		Tags:        tags,
		CurrentPath: "/tags/",
	}); err != nil {
		f.Close()
		return err
	}
	f.Close()

	// Generate individual tag pages in parallel
	type tagJob struct {
		tag   string
		pages []*content.Page
	}

	numWorkers := runtime.NumCPU()
	if numWorkers > len(tagPages) {
		numWorkers = len(tagPages)
	}
	if numWorkers < 1 {
		numWorkers = 1
	}

	jobChan := make(chan tagJob, len(tagPages))
	errChan := make(chan error, len(tagPages))
	var wg sync.WaitGroup

	// Start workers
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobChan {
				sortPages(job.pages, "date")

				tagDir := filepath.Join(tagsDir, job.tag)
				if err := os.MkdirAll(tagDir, 0755); err != nil {
					errChan <- err
					continue
				}

				tagPath := filepath.Join(tagDir, "index.html")
				f, err := os.Create(tagPath)
				if err != nil {
					errChan <- err
					continue
				}

				if err := b.templates.RenderTagPage(f, templates.TagPageData{
					Site:        siteData,
					Tag:         job.tag,
					Pages:       job.pages,
					CurrentPath: "/tags/" + job.tag + "/",
				}); err != nil {
					f.Close()
					errChan <- err
					continue
				}
				f.Close()
			}
		}()
	}

	// Send jobs
	for tag, pages := range tagPages {
		jobChan <- tagJob{tag: tag, pages: pages}
	}
	close(jobChan)

	// Wait for workers
	wg.Wait()
	close(errChan)

	// Check for errors
	for err := range errChan {
		return err
	}

	return nil
}

// defaultFontClient is replaced in tests so no test can reach the network.
var defaultFontClient = fonts.Google

// resolveDownloadedFonts adds downloaded Google Fonts families to the theme
// for this build, fetching any that are missing when downloads are allowed.
// It returns a warning for each family that is still unavailable.
func (b *Builder) resolveDownloadedFonts() (map[string]string, error) {
	missing := templates.UnhostedFamilies(b.cfg.Theme)
	if len(missing) == 0 {
		return nil, nil
	}
	client := b.opts.FontClient
	if client == nil {
		client = defaultFontClient()
	}
	opts := fonts.Options{Download: true, Client: client, Log: os.Stdout}
	switch {
	case b.opts.Strict:
		opts.Download = false
		opts.NoDownloadReason = "--strict does not download fonts; run leafpress build once, then commit " + fonts.Dir + "/"
	case b.opts.Offline:
		opts.Download = false
		opts.NoDownloadReason = "downloads are off (--offline or LEAFPRESS_OFFLINE), so system fonts are used"
	}
	result, err := fonts.Resolve(b.rootDir, missing, opts)
	if err != nil {
		return nil, err
	}
	b.cfg.Theme.Fonts = append(b.cfg.Theme.Fonts, result.Faces...)
	return result.Warnings, nil
}

// copyStatic copies the static directory
func (b *Builder) copyStatic() error {
	srcDir := filepath.Join(b.rootDir, "static")
	if _, err := os.Stat(srcDir); os.IsNotExist(err) {
		return nil // No static directory
	}

	// static/leafpress is the namespace built-ins materialize into; user
	// files there would be clobbered or shadow registry assets.
	if _, err := os.Stat(filepath.Join(srcDir, "leafpress")); err == nil {
		return fmt.Errorf("static/leafpress is reserved for leafpress built-in assets; move user files to another directory under static/")
	}

	dstDir := filepath.Join(b.outputDir, "static")
	return copyDir(srcDir, dstDir, b.rootDir)
}

// copyFavicons copies favicons from the user directory, falling back to the
// built-in asset registry's defaults. Selection is registry-driven
// (assets.RootBuiltins), so adding a root built-in cannot silently split
// CLI materialization from the renderer's manifest.
func (b *Builder) copyFavicons() error {
	if b.cfg.Site.Favicon != "" {
		if !strings.HasPrefix(b.cfg.Site.Favicon, "/static/") {
			return fmt.Errorf("site.favicon must point under /static/ for CLI builds; place the image in static/ so it is copied to the output")
		}
		return nil
	}
	for _, builtin := range assets.RootBuiltins() {
		name := builtin.Asset.EffectiveOutputPath()
		outPath := filepath.Join(b.outputDir, name)

		data, found, err := readRootOverride(b.rootDir, name)
		switch {
		case err != nil:
			// A user override that exists but cannot be read must not be
			// silently replaced by the built-in.
			return fmt.Errorf("failed to read %s override: %w", name, err)
		case found:
			// User override wins.
			if err := os.WriteFile(outPath, data, 0644); err != nil {
				return fmt.Errorf("failed to write %s: %w", name, err)
			}
		default:
			if err := os.WriteFile(outPath, builtin.Content(), 0644); err != nil {
				return fmt.Errorf("failed to write default %s: %w", name, err)
			}
		}
	}

	return nil
}

// materializeRequiredBuiltins writes non-root built-ins the site references:
// theme font faces/licenses and, when any page contains a Mermaid diagram,
// the self-hosted mermaid script (+ MIT license). Paths match the asset
// manifest and template URLs (_site/static/leafpress/...). Root favicons are
// copyFavicons' job.
func (b *Builder) materializeRequiredBuiltins(pages []*content.Page) error {
	// Shared selection list with the renderer (assets.RequiredBuiltinsForSite).
	for _, builtin := range assets.RequiredBuiltinsForSite(
		content.UsesMermaid(pages), b.cfg.Site.Favicon != "",
		b.cfg.Theme.FontHeading, b.cfg.Theme.FontBody, b.cfg.Theme.FontMono,
	) {
		if builtin.Asset.OutputPath != "" {
			continue // root favicons: copyFavicons owns user-override logic
		}
		logicalPath := builtin.Asset.LogicalPath
		outPath := filepath.Join(b.outputDir, filepath.FromSlash(logicalPath))
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(outPath, builtin.Content(), 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", logicalPath, err)
		}
	}
	return nil
}

// reconcileContentOptionalBuiltins updates only assets selected by page
// content. Theme font assets are independent of Markdown changes and do not
// need to be rewritten on every incremental rebuild.
func (b *Builder) reconcileContentOptionalBuiltins(pages []*content.Page) error {
	usesMermaid := content.UsesMermaid(pages)
	for _, logicalPath := range []string{assets.BuiltinMermaidJS, assets.BuiltinMermaidLicense} {
		outPath := filepath.Join(b.outputDir, filepath.FromSlash(logicalPath))
		if !usesMermaid {
			if err := os.Remove(outPath); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("failed to remove unused %s: %w", logicalPath, err)
			}
			continue
		}
		builtin, ok := assets.BuiltinByLogicalPath(logicalPath)
		if !ok {
			return fmt.Errorf("missing built-in asset %s", logicalPath)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(outPath, builtin.Content(), 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", logicalPath, err)
		}
	}
	return nil
}

func (b *Builder) refreshIncrementalContentArtifacts() error {
	// Missing URLs share the same navigation as the rest of the site.
	if err := b.generate404(b.siteData); err != nil {
		return err
	}
	if err := b.generateEverything(b.pages, b.siteData); err != nil {
		return err
	}
	if err := b.reconcileContentOptionalBuiltins(b.pages); err != nil {
		return err
	}
	if err := b.generateJSONFiles(b.pages, b.cfg.Features.Graph, true); err != nil {
		return err
	}
	if sitegen.HasOrigin(b.cfg.Site.BaseURL) {
		if err := b.generateSitemap(b.pages); err != nil {
			return err
		}
		if b.siteData.RSS {
			if err := b.generateRSS(b.pages, b.siteData); err != nil {
				return err
			}
		}
	}
	return nil
}

// generateCSS writes the combined stylesheet
func (b *Builder) generateCSS() error {
	data, _, err := readRootOverride(b.rootDir, "style.css")
	if err != nil {
		return fmt.Errorf("failed to read style.css: %w", err)
	}
	userCSS := string(data)
	outPath := filepath.Join(b.outputDir, "style.css")
	return os.WriteFile(outPath, []byte(sitegen.Styles(userCSS, b.cfg.Theme)), 0644)
}

// readRootOverride reads an optional project-root build input such as
// style.css or favicon.ico. found is false only when the file does not exist.
// The file gets the same boundary check as content and static/: a symlink
// that leaves the project is refused, so favicon.ico -> ~/.ssh/id_rsa cannot
// publish the target. Anything other than a regular file (a directory, a
// device) is an error, not a silent "no override".
func readRootOverride(root, name string) (data []byte, found bool, err error) {
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if err := content.CheckSymlinkEscape(root, path, info.Mode()); err != nil {
		return nil, false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if info, err = os.Stat(path); err != nil {
			return nil, false, err
		}
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("%s is not a regular file", name)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// generateRobotsTxt writes the robots.txt file
func (b *Builder) generateRobotsTxt() error {
	outPath := filepath.Join(b.outputDir, "robots.txt")
	return os.WriteFile(outPath, []byte(sitegen.Robots(b.cfg.Site.BaseURL)), 0644)
}

// generateSitemap writes the sitemap.xml file
func (b *Builder) generateSitemap(pages []*content.Page) error {
	outPath := filepath.Join(b.outputDir, "sitemap.xml")
	return os.WriteFile(outPath, []byte(sitegen.Sitemap(sitegen.RawPages(pages), b.cfg.Site.BaseURL)), 0644)
}

// generate404 writes the 404.html file
func (b *Builder) generate404(siteData templates.SiteData) error {
	html, err := sitegen.NotFound(b.templates, siteData)
	if err != nil {
		return err
	}
	outPath := filepath.Join(b.outputDir, "404.html")
	return os.WriteFile(outPath, []byte(html), 0644)
}

// generateRSS writes the global feed.xml plus one feed beside each section
// home and each tag page. RSS does its own XML encoding, so it receives the
// un-escaped spelling of every title and description.
func (b *Builder) generateRSS(pages []*content.Page, siteData templates.SiteData) error {
	rawSite := sitegen.RawSiteData(siteData, b.cfg.Site.BaseURL)
	for _, feed := range sitegen.Feeds(sitegen.RawPages(pages), rawSite, b.cfg.Site.BaseURL, time.Time{}) {
		outPath := filepath.Join(b.outputDir, filepath.FromSlash(feed.Path))
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(outPath, []byte(feed.Content), 0644); err != nil {
			return err
		}
	}
	return nil
}

// generateJSONFiles creates graph.json and/or search-index.json in a single pass.
// Callers pass genSearch=true in production: the index backs both full-text
// search and hover link previews.
func (b *Builder) generateJSONFiles(pages []*content.Page, genGraph, genSearch bool) error {
	// JSON encoding handles its own quoting, so the index carries the
	// un-escaped titles a reader actually typed.
	graphJSON, searchJSON, err := sitegen.GraphSearch(
		sitegen.RawPages(pages), b.linkResolver, b.siteData.BasePath, genGraph, genSearch,
	)
	if err != nil {
		return err
	}
	if graphJSON != "" {
		if err := os.WriteFile(filepath.Join(b.outputDir, "graph.json"), []byte(graphJSON), 0644); err != nil {
			return err
		}
	}
	if searchJSON != "" {
		if err := os.WriteFile(filepath.Join(b.outputDir, "search-index.json"), []byte(searchJSON), 0644); err != nil {
			return err
		}
	}
	return nil
}

// Helper functions

// pinSEODescriptions freezes the auto-generated description to an escaped
// value. Page.SEODescription otherwise derives it from HTMLContent through
// PlainContent, which decodes HTML entities and would hand quotes and
// angle brackets from body text straight to a meta attribute. Mirrors the
// same pin in the embedded renderer.
func pinSEODescriptions(pages []*content.Page) {
	for _, page := range pages {
		if page != nil && page.Description == "" {
			page.Description = html.EscapeString(page.SEODescription())
		}
	}
}

func filterPublishable(pages []*content.Page, mode string, includeDrafts bool) []*content.Page {
	var result []*content.Page
	for _, p := range pages {
		if content.Publishable(p, mode, includeDrafts) {
			result = append(result, p)
		}
	}
	return result
}

// buildSectionIndex creates a map of section -> pages for O(1) lookups
func buildSectionIndex(pages []*content.Page) map[string][]*content.Page {
	index, _ := sitegen.GroupSections(pages)
	return index
}

// getSectionPages projects the immediate notes and folders in a section.
func getSectionPages(section string, allPages []*content.Page) []*content.Page {
	children, _ := sitegen.GroupSections(allPages)
	return children[section]
}

// getSectionPagesFromIndex returns pages using the pre-built section index (O(1) lookup)
func (b *Builder) getSectionPagesFromIndex(section string) []*content.Page {
	if b.pagesBySection != nil {
		return slices.Clone(b.pagesBySection[section])
	}
	// Project the hierarchy if the cached index has not been built.
	return getSectionPages(section, b.pages)
}

func sortPages(pages []*content.Page, sortBy string) {
	switch sortBy {
	case "title":
		sort.SliceStable(pages, func(i, j int) bool {
			return pages[i].Title < pages[j].Title
		})
	case "growth":
		growthOrder := map[string]int{"seedling": 0, "budding": 1, "evergreen": 2, "": 3}
		sort.SliceStable(pages, func(i, j int) bool {
			return growthOrder[pages[i].Growth] < growthOrder[pages[j].Growth]
		})
	default: // date - use display date logic (modified if present, otherwise created)
		sort.SliceStable(pages, func(i, j int) bool {
			dateI := pages[i].Date
			if pages[i].HasModified() {
				dateI = pages[i].Modified
			}
			dateJ := pages[j].Date
			if pages[j].HasModified() {
				dateJ = pages[j].Modified
			}
			return dateI.After(dateJ)
		})
	}
}

// copyDir mirrors src into dst. root is the project directory: static assets
// reached through a symlink that leaves it are refused, on the same grounds
// as escaping content files.
func copyDir(src, dst, root string) error {
	// Collect files and create directories in first pass
	type fileCopy struct {
		src string
		dst string
	}
	var files []fileCopy

	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip hidden files
		if strings.HasPrefix(info.Name(), ".") {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// The font lock is build input, not a site asset.
		if rel, relErr := filepath.Rel(root, path); relErr == nil && filepath.ToSlash(rel) == fonts.LockFile {
			return nil
		}

		if err := content.CheckSymlinkEscape(root, path, info.Mode()); err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(dstPath, 0755)
		}

		files = append(files, fileCopy{src: path, dst: dstPath})
		return nil
	})
	if err != nil {
		return err
	}

	// Copy files in parallel
	if len(files) == 0 {
		return nil
	}

	numWorkers := runtime.NumCPU()
	if numWorkers > len(files) {
		numWorkers = len(files)
	}

	fileChan := make(chan fileCopy, len(files))
	errChan := make(chan error, numWorkers)
	var wg sync.WaitGroup

	// Start workers
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range fileChan {
				data, err := os.ReadFile(f.src)
				if err != nil {
					errChan <- err
					return
				}
				if err := os.WriteFile(f.dst, data, 0644); err != nil {
					errChan <- err
					return
				}
			}
		}()
	}

	// Send files to workers
	for _, f := range files {
		fileChan <- f
	}
	close(fileChan)

	// Wait for completion
	wg.Wait()
	close(errChan)

	// Return first error if any
	for err := range errChan {
		if err != nil {
			return err
		}
	}

	return nil
}

// extractBasePath extracts the path portion from a URL for subdirectory hosting
// e.g., "https://user.github.io/repo" -> "/repo"
// e.g., "https://example.com" -> ""
func extractBasePath(baseURL string) string {
	if baseURL == "" {
		return ""
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}

	return strings.TrimRight(parsed.EscapedPath(), "/")
}

// generateEverything is also refreshed for incremental additions, edits and deletions.
func (b *Builder) generateEverything(pages []*content.Page, site templates.SiteData) error {
	if !b.cfg.Navigation.Everything {
		return nil
	}
	markup, err := sitegen.EverythingIndex(b.templates, site, pages, b.cfg.Navigation)
	if err != nil {
		return err
	}
	output := filepath.Join(b.outputDir, "everything", "index.html")
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	return os.WriteFile(output, []byte(markup), 0644)
}
