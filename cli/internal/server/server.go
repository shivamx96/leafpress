package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gorilla/websocket"
	"github.com/shivamx96/leafpress/cli/internal/build"
	"github.com/shivamx96/leafpress/core/config"
	"github.com/shivamx96/leafpress/core/content"
)

// Options configures the server
type Options struct {
	Verbose bool

	// Host is the interface the dev server binds to. Empty means the default,
	// DefaultHost: loopback only. Set it to "0.0.0.0" to expose the preview on
	// the local network.
	Host string
}

// DefaultHost keeps `leafpress serve` on the loopback interface.
//
// The dev server has no authentication, serves whatever is in the output
// directory, and rebuilds from local files. Binding every interface — the old
// behaviour of an empty address — published a work-in-progress garden,
// including drafts when --drafts is set, to everyone on the coffee-shop Wi-Fi.
const DefaultHost = "127.0.0.1"

// Server handles the development server with live reload
type Server struct {
	cfg     atomic.Pointer[config.Config]
	builder *build.Builder
	opts    Options

	// WebSocket connections for live reload
	clients   map[*websocket.Conn]bool
	clientsMu sync.Mutex
	rebuildMu sync.Mutex

	// File watcher
	watcher *fsnotify.Watcher

	// ignore mirrors the scanner's exclusion rules so watch mode and a full
	// build agree on what counts as content.
	ignore *content.IgnoreMatcher
}

// New creates a new development server
func New(cfg *config.Config, builder *build.Builder, opts Options) *Server {
	s := &Server{
		builder: builder,
		opts:    opts,
		clients: make(map[*websocket.Conn]bool),
	}
	s.cfg.Store(cfg)
	return s
}

// Start runs the development server until ctx is cancelled. A cancelled ctx
// shuts the server down and returns nil.
func (s *Server) Start(ctx context.Context) error {
	cfg := s.cfg.Load()
	// Find available port on the configured interface
	host := s.opts.Host
	if host == "" {
		host = DefaultHost
	}
	port := cfg.Build.Port
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		// Try to find another port
		for i := 1; i <= 10; i++ {
			port = cfg.Build.Port + i
			listener, err = net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
			if err == nil {
				fmt.Printf("Port %d in use, using %d instead\n", cfg.Build.Port, port)
				break
			}
		}
		if err != nil {
			return fmt.Errorf("could not find available port: %w", err)
		}
	}

	defer listener.Close()

	// Set up file watcher
	s.watcher, err = fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("failed to create file watcher: %w", err)
	}
	defer s.watcher.Close()

	cwd := s.builder.RootDir()
	events := watchEvents(s.watcher)
	if err := s.refreshWatches(cwd, cfg); err != nil {
		return fmt.Errorf("failed to set up file watching: %w", err)
	}
	go s.watchFiles(events)

	// Set up HTTP handlers
	mux := http.NewServeMux()

	// Live reload WebSocket endpoint
	mux.HandleFunc("/_lr", s.handleWebSocket)

	// Serve static files with live reload injection
	mux.HandleFunc("/", s.handleStatic(cwd))

	server := &http.Server{
		Handler: mux,
	}

	// Stop serving when the caller cancels ctx, such as on Ctrl+C.
	stopShutdown := context.AfterFunc(ctx, func() {
		fmt.Println("\nShutting down...")
		server.Close()
	})
	defer stopShutdown()

	startPath := url.URL{Path: previewBasePath(cfg.Site.BaseURL) + "/"}
	fmt.Printf("\n  Server running at %s\n", displayURL(host, port)+strings.TrimPrefix(startPath.EscapedPath(), "/"))
	if host != DefaultHost {
		fmt.Printf("  Reachable from other machines on this network (--host %s)\n", host)
	}
	fmt.Println("  Press Ctrl+C to stop")

	// Serve always returns ErrServerClosed after Close; a requested shutdown
	// is a clean exit, not a failure.
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// previewBasePath uses the decoded path to match net/http's Request.URL.Path.
func previewBasePath(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(u.Path, "/")
}

// handleStatic serves static files with live reload script injection
func (s *Server) handleStatic(garden string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Resolve every file in this request against one successful build.
		cfg := s.cfg.Load()
		root := filepath.Join(garden, cfg.Build.OutputDir)

		// Disable caching for development
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")

		// Generated links include the deployment path. Markdown links that
		// start at the domain root must still resolve without it.
		requestPath := r.URL.Path
		if base := previewBasePath(cfg.Site.BaseURL); base != "" &&
			(requestPath == base || strings.HasPrefix(requestPath, base+"/")) {
			requestPath = strings.TrimPrefix(requestPath, base)
		}
		urlPath := filepath.FromSlash(strings.TrimPrefix(path.Clean(requestPath), "/"))
		if urlPath != "" && !filepath.IsLocal(urlPath) {
			http.NotFound(w, r)
			return
		}

		// Handle index files
		if urlPath == "" || urlPath == "." {
			urlPath = "index.html"
		}

		filePath := filepath.Join(root, urlPath)

		// Final safety check: ensure resolved path is within root
		absRoot, _ := filepath.Abs(root)
		absFile, _ := filepath.Abs(filePath)
		if !strings.HasPrefix(absFile, absRoot+string(filepath.Separator)) && absFile != absRoot {
			http.NotFound(w, r)
			return
		}

		// A dot is valid in a slug (for example, /v1.0/). Resolve the
		// actual directory or asset before trying a flat HTML page.
		info, err := os.Stat(filePath)
		if err == nil && info.IsDir() {
			filePath = filepath.Join(filePath, "index.html")
			info, err = os.Stat(filePath)
		} else if os.IsNotExist(err) && !strings.HasSuffix(filePath, ".html") {
			filePath += ".html"
			info, err = os.Stat(filePath)
		}

		if err != nil || info.IsDir() {
			// Serve custom 404.html if it exists
			notFoundPath := filepath.Join(root, "404.html")
			if content, readErr := os.ReadFile(notFoundPath); readErr == nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusNotFound)
				w.Write(s.injectLiveReload(content))
				return
			}
			http.NotFound(w, r)
			return
		}

		// For HTML files, read and inject live reload script
		if strings.HasSuffix(filePath, ".html") {
			content, err := os.ReadFile(filePath)
			if err != nil {
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(s.injectLiveReload(content))
			return
		}

		// For all other files, use http.ServeFile (handles content type,
		// range requests for media, caching headers, etc.)
		http.ServeFile(w, r, filePath)
	}
}

// injectLiveReload injects the live reload script before </body>
func (s *Server) injectLiveReload(content []byte) []byte {
	script := `<script>
(function() {
  var ws = new WebSocket('ws://' + location.host + '/_lr');
  ws.onmessage = function() { location.reload(); };
  ws.onclose = function() {
    console.log('Live reload disconnected. Retrying...');
    setTimeout(function() { location.reload(); }, 1000);
  };
})();
</script>`

	html := string(content)
	if idx := strings.LastIndex(html, "</body>"); idx != -1 {
		html = html[:idx] + script + "\n" + html[idx:]
	} else {
		html += script
	}
	return []byte(html)
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// handleWebSocket handles WebSocket connections for live reload
func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	s.clientsMu.Lock()
	s.clients[conn] = true
	clientCount := len(s.clients)
	s.clientsMu.Unlock()

	if s.opts.Verbose {
		log.Printf("Live reload: browser connected (%d total)", clientCount)
	}

	// Keep connection open
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			s.clientsMu.Lock()
			delete(s.clients, conn)
			clientCount = len(s.clients)
			s.clientsMu.Unlock()
			conn.Close()
			if s.opts.Verbose {
				log.Printf("Live reload: browser disconnected (%d remaining)", clientCount)
			}
			break
		}
	}
}

// notifyClients sends reload signal to all connected clients
func (s *Server) notifyClients() {
	s.clientsMu.Lock()
	defer s.clientsMu.Unlock()

	for conn := range s.clients {
		if err := conn.WriteMessage(websocket.TextMessage, []byte("reload")); err != nil {
			conn.Close()
			delete(s.clients, conn)
		}
	}
}

// watchEvents keeps draining fsnotify while a build or watch update is in
// progress. On Windows the same OS thread delivers events and answers Add
// and Remove requests. If it blocks sending an event, neither can complete.
// Closing the watcher ends the queue, even when the consumer has stopped.
func watchEvents(w *fsnotify.Watcher) <-chan fsnotify.Event {
	events := make(chan fsnotify.Event)
	go func() {
		defer close(events)
		var queue []fsnotify.Event
		for {
			var out chan fsnotify.Event
			var next fsnotify.Event
			if len(queue) > 0 {
				out, next = events, queue[0]
			}
			select {
			case event, ok := <-w.Events:
				if !ok {
					return
				}
				queue = append(queue, event)
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				log.Printf("Watcher error: %v", err)
			case out <- next:
				queue[0] = fsnotify.Event{}
				queue = queue[1:]
			}
		}
	}()
	return events
}

// watchFiles watches for file changes and triggers rebuilds
func (s *Server) watchFiles(events <-chan fsnotify.Event) {
	// Keep every path observed during the debounce window. The watcher loop
	// performs rebuilds serially, and rebuildMu also protects against rebuilds
	// initiated elsewhere.
	var timer *time.Timer
	var timerC <-chan time.Time
	pending := make(map[string]build.ChangeType)

	// Get working directory for relative path calculation
	cwd := s.builder.RootDir()

	for {
		select {
		case event, ok := <-events:
			if !ok {
				if timer != nil {
					timer.Stop()
				}
				return
			}

			isConfig := s.builder.IsConfigPath(event.Name)
			if isConfig {
				// All spellings of the selected path share one pending change.
				event.Name = s.builder.ConfigPath()
			}
			relPath, err := filepath.Rel(cwd, event.Name)
			if !isConfig && (err != nil || !filepath.IsLocal(relPath)) {
				// A selected config may be outside the garden. Its neighbors
				// are never garden content.
				continue
			}

			ext := filepath.Ext(event.Name)
			isStaticFile := isStaticTree(relPath)

			// Determine change type
			var changeType build.ChangeType
			if event.Has(fsnotify.Rename) && (isConfig || (!isStaticFile && ext == ".md")) {
				changeType = build.ChangeRename
			} else if event.Op&fsnotify.Remove != 0 {
				changeType = build.ChangeDelete
			} else if event.Op&fsnotify.Create != 0 {
				changeType = build.ChangeCreate
			} else if event.Op&fsnotify.Write != 0 {
				changeType = build.ChangeModify
			} else {
				continue
			}

			if changeType == build.ChangeCreate {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					if err := s.addWatchDirs(cwd, event.Name); err != nil && s.opts.Verbose {
						log.Printf("Failed to watch new directory %s: %v", event.Name, err)
					}
					continue
				}
			}

			// Check if it's a file we care about
			if !isConfig && ext != ".md" && ext != ".css" && !isStaticFile {
				continue
			}

			if !isConfig {
				excluded, err := s.excludedWatchPath(relPath, filepath.Dir(relPath))
				if err != nil {
					log.Printf("Failed to inspect change in %s: %v", relPath, err)
					continue
				}
				if excluded {
					if s.opts.Verbose {
						log.Printf("Ignoring change in excluded path: %s", relPath)
					}
					continue
				}
			}

			if s.opts.Verbose {
				log.Printf("File changed: %s (type: %d)", relPath, changeType)
			}

			pending[event.Name] = mergeChangeType(pending[event.Name], changeType)
			if timer == nil {
				timer = time.NewTimer(100 * time.Millisecond)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(100 * time.Millisecond)
			}
			timerC = timer.C

		case <-timerC:
			s.rebuildPending(pending)
			timerC = nil
		}
	}
}

func (s *Server) rebuildPending(pending map[string]build.ChangeType) {
	// Reload before processing any notes in this batch. A full build covers
	// the entire batch, including renames. Retry failures on the next edit.
	configPath := s.builder.ConfigPath()
	if change, ok := pending[configPath]; ok {
		if s.rebuildIncremental(configPath, change) {
			clear(pending)
		}
		return
	}
	paths := make([]string, 0, len(pending))
	for path := range pending {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		if pending[path] == build.ChangeRename {
			// On failure keep the batch for the next edit. The old state
			// still contains the source path and cannot be updated piecemeal.
			if s.rebuildIncremental(path, pending[path]) {
				clear(pending)
			}
			return
		}
	}
	for _, path := range paths {
		s.rebuildIncremental(path, pending[path])
	}
	clear(pending)
}

func mergeChangeType(previous, next build.ChangeType) build.ChangeType {
	if previous == build.ChangeRename || next == build.ChangeRename {
		return build.ChangeRename
	}
	if next == build.ChangeDelete || next == build.ChangeCreate {
		return next
	}
	if previous == build.ChangeCreate || previous == build.ChangeDelete {
		return previous
	}
	return build.ChangeModify
}

func (s *Server) rebuildIncremental(changedPath string, changeType build.ChangeType) bool {
	s.rebuildMu.Lock()
	defer s.rebuildMu.Unlock()

	// Get relative path for display
	cwd := s.builder.RootDir()
	relPath, _ := filepath.Rel(cwd, changedPath)
	if relPath == "" {
		relPath = changedPath
	}

	if s.opts.Verbose {
		fmt.Printf("Rebuilding (%s)...\n", relPath)
	} else {
		fmt.Println("Rebuilding...")
	}
	start := time.Now()

	stats, err := s.builder.RebuildIncremental(changedPath, changeType)
	if err != nil {
		fmt.Printf("Build error: %v\n", err)
		return false
	}

	if cfg := stats.ReloadedConfig; cfg != nil {
		s.cfg.Store(cfg)
		if s.watcher != nil {
			if err := s.refreshWatches(cwd, cfg); err != nil {
				log.Printf("Failed to refresh file watches: %v", err)
			}
		}
	}

	elapsed := time.Since(start)
	if stats.FullRebuild {
		fmt.Printf("Full rebuild in %s\n", elapsed.Round(time.Millisecond))
	} else {
		fmt.Printf("Rebuilt %d pages in %s\n", stats.PagesRebuilt, elapsed.Round(time.Millisecond))
	}

	// Notify connected browsers to reload
	s.clientsMu.Lock()
	clientCount := len(s.clients)
	s.clientsMu.Unlock()

	if clientCount > 0 {
		s.notifyClients()
		if s.opts.Verbose {
			fmt.Printf("Notified %d browser(s) to reload\n", clientCount)
		}
	}
	return true
}

// displayURL renders the address a browser should open. A wildcard bind has
// no single hostname, so point the reader at loopback, which is always one of
// the interfaces it covers.
func displayURL(host string, port int) string {
	switch host {
	case "0.0.0.0", "::", "":
		host = "localhost"
	case "127.0.0.1":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
}

// isStaticTree reports whether a project-relative path is static/ or inside
// it. That tree is reserved for the scanner but still watched: its files are
// copied verbatim into the site.
func isStaticTree(relPath string) bool {
	return relPath == "static" ||
		strings.HasPrefix(relPath, "static"+string(filepath.Separator))
}

// Some backends keep the first path used to watch a directory. Use the
// garden's spelling even when the config is the only watched file there,
// so sibling events remain local if an ignore rule is later removed.
func configWatchDir(garden, selected string) string {
	dir := filepath.Dir(selected)
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return dir
	}
	realGarden, err := filepath.EvalSymlinks(garden)
	if err != nil {
		return dir
	}
	rel, err := filepath.Rel(realGarden, realDir)
	if err != nil || !filepath.IsLocal(rel) {
		// A symlink inside the garden can also point outside it.
		return realDir
	}
	return filepath.Join(garden, rel)
}

// Check a file or directory against the scan rules. Keep source static/
// watched because its files are copied even when excluded from content.
func (s *Server) excludedWatchPath(rel, dir string) (bool, error) {
	if isStaticTree(rel) {
		return false, nil
	}
	if content.IsExcluded(rel, s.ignore) {
		return true, nil
	}
	return s.builder.IsOutputPath(dir)
}

// refreshWatches runs at startup and on the watcher goroutine after a
// successful config rebuild. Rules apply to both files and whole subtrees.
func (s *Server) refreshWatches(garden string, cfg *config.Config) error {
	ignore, err := content.NewIgnoreMatcher(cfg.Build.Ignore)
	if err != nil {
		return err
	}
	s.ignore = ignore
	configDir := configWatchDir(garden, s.builder.ConfigPath())
	for _, dir := range s.watcher.WatchList() {
		rel, err := filepath.Rel(garden, dir)
		if err != nil || dir == configDir {
			continue
		}
		excluded, err := s.excludedWatchPath(rel, rel)
		if err != nil {
			return err
		}
		if !excluded {
			continue
		}
		if err := s.watcher.Remove(dir); err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
			log.Printf("Failed to remove watch for %s: %v", dir, err)
		}
	}
	if err := s.addWatchDirs(garden, garden); err != nil {
		return err
	}
	// Watch editor replacements even outside the garden or in an ignored directory.
	return s.watcher.Add(configDir)
}

// Evaluate a newly created subtree against the garden's root-relative globs.
func (s *Server) addWatchDirs(garden, root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		// Skip non-directories
		if !info.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(garden, path)
		if err != nil {
			return err
		}
		excluded, err := s.excludedWatchPath(rel, rel)
		if err != nil {
			return err
		}
		if excluded {
			return filepath.SkipDir
		}

		// Add to watcher
		if err := s.watcher.Add(path); err != nil {
			if s.opts.Verbose {
				log.Printf("Failed to watch %s: %v", path, err)
			}
		}

		return nil
	})
}
