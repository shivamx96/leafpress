package templates

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"html"
	htmltemplate "html/template"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"text/template" // text/template used instead of html/template for performance — safe because leafpress is a trusted-content SSG (single author, no user-submitted input)
	"unicode"

	"github.com/shivamx96/leafpress/core/assets"
	"github.com/shivamx96/leafpress/core/config"
	"github.com/shivamx96/leafpress/core/content"
	"golang.org/x/text/unicode/norm"
)

// Heading links and the table of contents share the same fragments.
var (
	headingRegex = regexp.MustCompile(`(?s)<h([23])\b([^>]*)>(.*?)</h[23]>`)
	htmlTagRegex = regexp.MustCompile(`<[^>]*>`)
	idAttrRegex  = regexp.MustCompile(`(?i)\s+id\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
)

// Cached templates singleton (parsed once at first use)
var (
	cachedTemplates *Templates
	templateFuncs   template.FuncMap
)

// pageImageURL joins validated, HTML-escaped fields without re-encoding
// remote URLs or interpreting local paths relative to the current note.
func pageImageURL(base, image string) string {
	scheme, _, absolute := strings.Cut(image, "://")
	if base == "" || (absolute && (strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http"))) {
		return image
	}
	return base + "/" + strings.TrimPrefix(image, "/")
}

func init() {
	templateFuncs = template.FuncMap{
		"footerText":        htmltemplate.HTMLEscapeString,
		"growthEmoji":       growthEmoji,
		"growthDescription": growthDescription,
		"tagKey":            content.TagKey,
		"pageImageURL":      pageImageURL,
		"safeHTML":          func(s string) string { return s },
		"safeCSS":           func(s string) string { return s },
		"fontPreloads":      fontPreloads,
		"hasPrefix":         strings.HasPrefix,
		"navActive": func(current, path string) bool {
			path = strings.TrimRight(path, "/")
			if path == "" {
				return current == "/"
			}
			return current == path || strings.HasPrefix(current, path+"/")
		},
	}
}

// Templates holds all parsed templates
type Templates struct {
	base     *template.Template
	page     *template.Template
	index    *template.Template
	tagIndex *template.Template
	tagPage  *template.Template
	notFound *template.Template
}

// PageData is the data passed to page templates
type PageData struct {
	Site        SiteData
	Page        *content.Page
	Content     string
	TOC         []TOCItem
	CurrentPath string // Current page path for nav active state
}

// TOCItem represents a table of contents entry
type TOCItem struct {
	ID    string
	Text  string
	Level int
}

// IndexData is the data passed to index templates
type IndexData struct {
	Page        *content.Page // Authored section home, nil for generated listings
	Site        SiteData
	Title       string
	Pages       []*content.Page
	Intro       string // Optional intro content for section indexes
	ShowList    bool   // Show the page list
	CurrentPath string // Current page path for nav active state
}

// HasSectionFeed excludes the home page and the generated Everything listing.
// A real section named "everything" can still have its own feed.
func (d IndexData) HasSectionFeed() bool {
	return d.Site.RSS && d.CurrentPath != "" && d.CurrentPath != "/" &&
		!(d.Site.Everything && d.CurrentPath == "/everything/")
}

// TagIndexData is the data passed to the tags index template
type TagIndexData struct {
	Site        SiteData
	Tags        []TagInfo
	CurrentPath string // Current page path for nav active state
}

// TagPageData is the data passed to individual tag pages
type TagPageData struct {
	Site        SiteData
	Tag         string
	Pages       []*content.Page
	CurrentPath string // Current page path for nav active state
}

// TagInfo holds tag name and count
type TagInfo struct {
	Name  string
	Count int
}

// NotFoundData is the data passed to the 404 template
type NotFoundData struct {
	Site        SiteData
	CurrentPath string
}

// FooterAttribution is optional host branding for renderer consumers. Keeping
// it structured prevents hosted callers from injecting raw footer HTML.
type FooterAttribution struct {
	Name string
	URL  string
}

// SiteData contains site-wide information
type SiteData struct {
	Title               string
	Description         string // Site-wide meta description
	Author              string
	Everything          bool
	Nav                 []config.NavItem
	Theme               config.Theme
	BaseURL             string
	BasePath            string // Path portion of BaseURL (e.g., "/repo-name" for GitHub Pages)
	Image               string // Default OG image path
	Favicon             string // Custom site-relative raster icon
	TOC                 bool
	Graph               bool
	Search              bool
	RSS                 bool
	Sharing             bool
	HeadExtra           string // Custom HTML to inject in <head>
	FooterAttribution   *FooterAttribution
	Footer              string // Raw plain text, escaped at template output
	HideGeneratorCredit bool
	CopyrightFallback   string
	ClientScriptPath    string // Content-hashed shared client bundle, relative to the site root
}

// ClientScriptAsset renders the site-wide client code once and returns its
// content-addressed output path. Pages can then share this file instead of
// embedding the same JavaScript in every HTML document.
func (t *Templates) ClientScriptAsset(site SiteData) (string, string, error) {
	data := struct{ Site SiteData }{Site: site}
	scripts := make([]string, 0, 2)
	for _, name := range []string{"clientScriptMain", "clientScriptMermaid"} {
		var rendered bytes.Buffer
		if err := t.base.ExecuteTemplate(&rendered, name, data); err != nil {
			return "", "", err
		}
		if script := strings.TrimSpace(rendered.String()); script != "" {
			scripts = append(scripts, script)
		}
	}

	if len(scripts) == 0 {
		return "", "", fmt.Errorf("leafpress client script not found")
	}
	content := strings.Join(scripts, "\n\n") + "\n"

	hash := sha256.Sum256([]byte(content))
	return fmt.Sprintf("static/leafpress/app.%x.js", hash[:16]), content, nil
}

// New returns a cached Templates instance (parsed once, reused on subsequent calls)
func New() (*Templates, error) {
	// Return cached templates if already parsed
	if cachedTemplates != nil {
		return cachedTemplates, nil
	}

	// Parse base template
	base, err := template.New("base").Funcs(templateFuncs).Parse(baseTemplate)
	if err != nil {
		return nil, err
	}

	// Clone base and add page-specific templates
	page, err := template.Must(base.Clone()).Parse(pageTemplate)
	if err != nil {
		return nil, err
	}

	index, err := template.Must(base.Clone()).Parse(indexTemplate)
	if err != nil {
		return nil, err
	}

	tagIndex, err := template.Must(base.Clone()).Parse(tagIndexTemplate)
	if err != nil {
		return nil, err
	}

	tagPage, err := template.Must(base.Clone()).Parse(tagPageTemplate)
	if err != nil {
		return nil, err
	}

	notFound, err := template.Must(base.Clone()).Parse(notFoundTemplate)
	if err != nil {
		return nil, err
	}

	cachedTemplates = &Templates{
		base:     base,
		page:     page,
		index:    index,
		tagIndex: tagIndex,
		tagPage:  tagPage,
		notFound: notFound,
	}

	return cachedTemplates, nil
}

// RenderPage renders a content page
func (t *Templates) RenderPage(w io.Writer, data PageData) error {
	bw := bufio.NewWriterSize(w, 8192)
	if err := t.page.Execute(bw, data); err != nil {
		return err
	}
	return bw.Flush()
}

// RenderIndex renders a section index page
func (t *Templates) RenderIndex(w io.Writer, data IndexData) error {
	bw := bufio.NewWriterSize(w, 8192)
	if err := t.index.Execute(bw, data); err != nil {
		return err
	}
	return bw.Flush()
}

// RenderTagIndex renders the tags index page
func (t *Templates) RenderTagIndex(w io.Writer, data TagIndexData) error {
	bw := bufio.NewWriterSize(w, 4096)
	if err := t.tagIndex.Execute(bw, data); err != nil {
		return err
	}
	return bw.Flush()
}

// RenderTagPage renders an individual tag page
func (t *Templates) RenderTagPage(w io.Writer, data TagPageData) error {
	bw := bufio.NewWriterSize(w, 8192)
	if err := t.tagPage.Execute(bw, data); err != nil {
		return err
	}
	return bw.Flush()
}

// RenderNotFound renders the 404 page
func (t *Templates) RenderNotFound(w io.Writer, data NotFoundData) error {
	bw := bufio.NewWriterSize(w, 4096)
	if err := t.notFound.Execute(bw, data); err != nil {
		return err
	}
	return bw.Flush()
}

func growthEmoji(growth string) string {
	switch growth {
	case "seedling":
		return "🌱"
	case "budding":
		return "🌿"
	case "evergreen":
		return "🌳"
	default:
		return ""
	}
}

func growthDescription(growth string) string {
	switch growth {
	case "seedling":
		return "Seedling: Early idea, still developing"
	case "budding":
		return "Budding: Growing, but not yet complete"
	case "evergreen":
		return "Evergreen: Fully grown and refined"
	default:
		return ""
	}
}

// FontCSS returns every self-hosted @font-face rule for the theme — bundled
// built-in families plus custom static/fonts/ declarations. It is composed
// into the generated stylesheet (site.Styles), not inlined per page, so
// browsers download the rules once.
func FontCSS(theme config.Theme) string {
	return assets.FontFaceCSS(theme.FontHeading, theme.FontBody, theme.FontMono) +
		customFontCSS(theme.Fonts)
}

// fontFormats maps custom font file extensions to CSS src format() names.
var fontFormats = map[string]string{
	".woff2": "woff2",
	".woff":  "woff",
	".ttf":   "truetype",
	".otf":   "opentype",
}

var fontMIMETypes = map[string]string{
	".woff2": "font/woff2",
	".woff":  "font/woff",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
}

// fontPreload describes one self-hosted face linked from every page head.
// Fields are exported because Go templates can only access exported fields.
type fontPreload struct {
	Path        string
	ContentType string
}

// fontPreloads resolves one normal Latin/regular face for each selected theme
// family, preserving role order (heading, body, mono). Families and files are
// deduplicated so assigning the same font to multiple roles never creates
// duplicate fetch hints. Families without a self-hosted source have nothing
// to preload.
func fontPreloads(theme config.Theme) []fontPreload {
	families := []string{theme.FontHeading, theme.FontBody, theme.FontMono}
	seenFamilies := map[string]bool{}
	seenPaths := map[string]bool{}
	preloads := make([]fontPreload, 0, len(families))

	for _, family := range families {
		if family == "" || seenFamilies[family] {
			continue
		}
		seenFamilies[family] = true

		if face, ok := assets.BuiltinFontPreloadFace(family); ok {
			if !seenPaths[face.LogicalPath] {
				seenPaths[face.LogicalPath] = true
				preloads = append(preloads, fontPreload{
					Path:        assets.EscapedURLPath(face.LogicalPath),
					ContentType: "font/woff2",
				})
			}
			continue
		}

		if face, ok := customFontPreloadFace(theme.Fonts, family); ok {
			fontPath := assets.EscapedURLPath(face.File)
			if !seenPaths[fontPath] {
				seenPaths[fontPath] = true
				preloads = append(preloads, fontPreload{
					Path:        fontPath,
					ContentType: fontMIMETypes[strings.ToLower(path.Ext(face.File))],
				})
			}
		}
	}

	return preloads
}

// customFontPreloadFace prefers the first normal face that can render weight
// 400, then falls back to the first normal face. Config validation guarantees
// the file extension and weight syntax before templates render.
func customFontPreloadFace(faces []config.FontFace, family string) (config.FontFace, bool) {
	var fallback config.FontFace
	for _, face := range faces {
		style := face.Style
		if style == "" {
			style = "normal"
		}
		if face.Family != family || style != "normal" || !coversBasicLatin(face.UnicodeRange) {
			continue
		}
		if fallback.File == "" {
			fallback = face
		}
		weight := face.Weight
		if weight == "" || weight == "400" {
			return face, true
		}
		var low, high int
		if _, err := fmt.Sscanf(weight, "%d %d", &low, &high); err == nil && low <= 400 && high >= 400 {
			return face, true
		}
	}
	return fallback, fallback.File != ""
}

// coversBasicLatin reports whether a face's unicode-range includes plain
// ASCII text, so preloading picks the Latin subset of a split family rather
// than an extension subset most pages never use.
func coversBasicLatin(unicodeRange string) bool {
	if unicodeRange == "" {
		return true
	}
	for _, part := range strings.Split(unicodeRange, ",") {
		part = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "U+"))
		low, high, isRange := strings.Cut(part, "-")
		if !isRange {
			high = low
		}
		start, errLow := strconv.ParseUint(strings.ReplaceAll(low, "?", "0"), 16, 32)
		end, errHigh := strconv.ParseUint(strings.ReplaceAll(high, "?", "F"), 16, 32)
		if errLow == nil && errHigh == nil && start <= 'a' && end >= 'z' {
			return true
		}
	}
	return false
}

// customFontCSS renders @font-face rules for the theme's custom local font
// declarations. URLs are site-relative like the built-in faces (the rules
// live in the root-served stylesheet) with segments escaped as defense in
// depth. Empty weight/style/display fall back to "400", "normal", and
// "swap" (the same defaults config validation documents).
func customFontCSS(faces []config.FontFace) string {
	var sb strings.Builder
	for _, face := range faces {
		weight := face.Weight
		if weight == "" {
			weight = "400"
		}
		style := face.Style
		if style == "" {
			style = "normal"
		}
		display := face.Display
		if display == "" {
			display = "swap"
		}
		format := fontFormats[strings.ToLower(path.Ext(face.File))]
		if format == "" {
			// Validation rejects unknown extensions; never emit format("")
			// if an unvalidated Theme reaches this point.
			continue
		}
		unicodeRange := ""
		if face.UnicodeRange != "" {
			unicodeRange = "\n  unicode-range: " + face.UnicodeRange + ";"
		}
		fmt.Fprintf(&sb, `@font-face {
  font-family: "%s";
  font-style: %s;
  font-weight: %s;
  font-display: %s;
  src: url("%s") format("%s");%s
}
`, face.Family, style, weight, display, assets.EscapedURLPath(face.File), format, unicodeRange)
	}
	return sb.String()
}

// UnhostedFontWarning is the canonical author-facing message for a family
// with no self-hosted source. The CLI and the renderer must emit exactly
// this string so warnings stay greppable and support-friendly.
func UnhostedFontWarning(family string) string {
	return fmt.Sprintf(
		"font family %q is not bundled or declared under theme.fonts; falling back to system fonts",
		family)
}

// UnhostedFamilies returns the configured families that have no self-hosted
// source: neither in the bundled set nor declared as custom local fonts.
// These fall back to the CSS system stacks and callers should warn the
// author; the CLI first tries to download them from Google Fonts.
func UnhostedFamilies(theme config.Theme) []string {
	var out []string
	seen := map[string]bool{}
	for _, font := range []string{theme.FontHeading, theme.FontBody, theme.FontMono} {
		if font == "" || assets.IsBuiltinFontFamily(font) || theme.DeclaresFamily(font) || seen[font] {
			continue
		}
		seen[font] = true
		out = append(out, font)
	}
	return out
}

// ExtractTOC extracts headings from HTML content and adds IDs to them
func ExtractTOC(htmlContent string) (string, []TOCItem) {
	return PrepareHeadings(htmlContent, true)
}

// PrepareHeadings links headings and optionally builds the table of contents.
// When the TOC is hidden, keep existing fragments from Goldmark or raw HTML.
func PrepareHeadings(htmlContent string, showTOC bool) (string, []TOCItem) {
	if !strings.Contains(htmlContent, "<h2") && !strings.Contains(htmlContent, "<h3") {
		return htmlContent, nil
	}
	var toc []TOCItem
	// Preserve IDs outside the headings we rewrite (including h1 and h4–h6).
	// Each entry also tracks the next suffix to try for that base.
	nextSuffix := map[string]int{
		"lp-nav-tools": 1, "lp-graph-overlay": 1, "lp-graph-panel-body": 1, "lp-graph-help": 1,
		"lp-search-overlay": 1, "lp-search-input": 1, "lp-search-results": 1,
	}
	legacy := make(map[string]bool)
	for _, tag := range htmlTagRegex.FindAllString(htmlContent, -1) {
		attr := idAttrRegex.FindStringSubmatch(tag)
		if attr == nil {
			continue
		}
		id := html.UnescapeString(strings.Trim(attr[1], `"'`))
		if strings.HasPrefix(tag, "<h2 ") || strings.HasPrefix(tag, "<h3 ") {
			if !showTOC && id != "" {
				legacy[id] = true
			}
		} else {
			nextSuffix[id] = 1
		}
	}

	modifiedHTML := headingRegex.ReplaceAllStringFunc(htmlContent, func(match string) string {
		// Extract level, attributes, and text
		matches := headingRegex.FindStringSubmatch(match)
		if len(matches) != 4 {
			return match
		}

		level := matches[1]
		attrs := matches[2]
		text := matches[3]

		// Strip HTML tags from text for TOC display
		plainText := htmlTagRegex.ReplaceAllString(text, "")
		// Unescape HTML entities (e.g., &amp; -> &, &#39; -> ')
		plainText = html.UnescapeString(plainText)

		// Reserve pre-existing fragments before allocating new ones so a
		// preceding heading cannot steal a later heading's old link.
		var oldID string
		if !showTOC {
			if attr := idAttrRegex.FindStringSubmatch(attrs); attr != nil {
				oldID = html.UnescapeString(strings.Trim(attr[1], `"'`))
				delete(legacy, oldID)
			}
		}
		// A generated suffix can itself occur as a heading ("Setup-1").
		base := generateHeadingID(plainText)
		id := base
		for n := max(1, nextSuffix[base]); nextSuffix[id] != 0 || legacy[id]; n++ {
			id = base + "-" + strconv.Itoa(n)
			if !legacy[base] {
				nextSuffix[base] = n + 1
			}
		}
		nextSuffix[id] = 1

		if showTOC {
			// Templates use text/template. Escape decoded author text again
			// before it reaches the table of contents.
			toc = append(toc, TOCItem{
				ID:    id,
				Text:  html.EscapeString(plainText),
				Level: int(level[0] - '0'),
			})
		}

		attrs = idAttrRegex.ReplaceAllString(attrs, "")
		headingID, anchorID := id, ""
		if oldID != "" && nextSuffix[oldID] == 0 {
			// Keep the original id on the heading. The link itself can
			// serve as the target of the new readable fragment.
			nextSuffix[oldID] = 1
			headingID = html.EscapeString(oldID)
			anchorID = ` id="` + id + `"`
		}
		label := strings.TrimSpace(plainText)
		if label == "" {
			label = id
		}
		anchor := `<a class="lp-heading-anchor"` + anchorID + ` href="#` + id + `" aria-label="Link to ` + html.EscapeString(label) + `">#</a>`
		return "<h" + level + attrs + " id=\"" + headingID + "\">" + text + " " + anchor + "</h" + level + ">"
	})

	return modifiedHTML, toc
}

// generateHeadingID creates a URL-safe ID from heading text
func generateHeadingID(text string) string {
	var id strings.Builder
	separator := false
	afterLetter := false
	// The emoji presentation of the information symbol is classified
	// as a letter. Preserve the existing fragment for "ℹ️ Info".
	text = strings.ReplaceAll(text, "ℹ️", "")
	for _, r := range norm.NFC.String(text) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			if separator && id.Len() > 0 {
				id.WriteByte('-')
			}
			id.WriteRune(unicode.ToLower(r))
			separator = false
			afterLetter = unicode.IsLetter(r)
		case unicode.IsMark(r) && afterLetter:
			id.WriteRune(r)
		case r <= unicode.MaxASCII || unicode.IsSpace(r):
			separator = true
			afterLetter = false
		default:
			// Typographic apostrophes and symbols were historically dropped.
			afterLetter = false
		}
	}
	if id.Len() == 0 {
		return "heading"
	}
	return id.String()
}

// Template strings
const baseTemplate = `<!DOCTYPE html>
<html lang="en" class="lp-no-js" data-lp-theme="{{.Site.Theme.ResolvedPreset}}">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0{{if eq .Site.Theme.NavStyle "bottom"}}, viewport-fit=cover{{end}}">
  <meta name="color-scheme" content="light dark">
  <script>
    // Resolve the theme before styles load to avoid flashing the wrong scheme.
    (function() {
      document.documentElement.classList.replace('lp-no-js', 'lp-js');
      var preference = 'system';
      try {
        var storedPreference = localStorage.getItem('theme');
        if (storedPreference === 'light' || storedPreference === 'dark') {
          preference = storedPreference;
        }
      } catch (error) {
        // Storage can be unavailable in privacy-restricted browsing contexts.
      }
      var theme = preference === 'system'
        ? (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')
        : preference;
      document.documentElement.setAttribute('data-theme-preference', preference);
      document.documentElement.setAttribute('data-theme', theme);
    })();
  </script>
  <title>{{block "title" .}}{{.Site.Title}}{{end}}</title>
  {{block "seo" .}}{{end}}
  {{if .Site.Favicon}}<link rel="icon" href="{{.Site.BasePath}}{{.Site.Favicon}}">
  <link rel="apple-touch-icon" href="{{.Site.BasePath}}{{.Site.Favicon}}">{{else}}<link rel="icon" type="image/svg+xml" href="{{.Site.BasePath}}/favicon.svg">
  <link rel="icon" type="image/png" sizes="96x96" href="{{.Site.BasePath}}/favicon-96x96.png">
  <link rel="icon" type="image/x-icon" href="{{.Site.BasePath}}/favicon.ico">{{end}}
  {{- if .Site.RSS}}
  <link rel="alternate" type="application/rss+xml" title="{{.Site.Title}}" href="{{.Site.BasePath}}/feed.xml">{{end}}
  {{block "feeds" .}}{{end}}
  {{range fontPreloads .Site.Theme}}<link rel="preload" href="{{$.Site.BasePath}}/{{.Path}}" as="font" type="{{.ContentType}}" crossorigin>
  {{end}}
  <style>
    :root {
      color-scheme: light;
      --lp-font-heading: "{{.Site.Theme.FontHeading}}", Georgia, serif;
      --lp-font-body: "{{.Site.Theme.FontBody}}", system-ui, -apple-system, sans-serif;
      --lp-font-mono: "{{.Site.Theme.FontMono}}", "Fira Code", "Courier New", monospace;
      --lp-accent: {{.Site.Theme.Accent}};
      --lp-font-xs: 0.75rem;
      --lp-font-sm: 0.875rem;
      --lp-font-base: 1rem;
      --lp-font-lg: 1.25rem;
      --lp-font-xl: 1.5rem;
      --lp-font-2xl: 1.75rem;
      --lp-font-3xl: 2rem;
      --lp-font-display: 6rem;
      --lp-radius-sm: 4px;
      --lp-radius-md: 8px;
      --lp-radius-lg: 12px;
      --lp-radius-full: 9999px;
      --lp-bg: #ffffff;
      --lp-text: #1a1a1a;
      --lp-text-muted: #666666;
      --lp-border: #e5e5e5;
      --lp-code-bg: #f7f7f7;
      --lp-max-width: 680px;
      --lp-nav-height: 60px;
    }
    {{if .Site.Theme.Background.Light}}
    :root {
      --lp-bg: {{.Site.Theme.Background.Light | safeCSS}};
    }
    {{end}}
    {{if eq .Site.Theme.NavStyle "sticky"}}
    .lp-nav {
      position: sticky;
      top: 0;
      z-index: 100;
      backdrop-filter: blur(16px);
      -webkit-backdrop-filter: blur(16px);
    }
    {{end}}
    {{if eq .Site.Theme.NavStyle "glassy"}}
    .lp-nav {
      z-index: 100;
      backdrop-filter: blur(16px);
      -webkit-backdrop-filter: blur(16px);
    }
    {{end}}

    [data-theme="dark"] {
      color-scheme: dark;
      --lp-bg: #1a1a1a;
      --lp-text: #e5e5e5;
      --lp-text-muted: #a0a0a0;
      --lp-border: #333333;
      --lp-code-bg: #2a2a2a;
    }
    {{if .Site.Theme.Background.Dark}}
    [data-theme="dark"] {
      --lp-bg: {{.Site.Theme.Background.Dark | safeCSS}};
    }
    {{end}}
  </style>
  <link rel="stylesheet" href="{{.Site.BasePath}}/style.css">
  {{if .Site.ClientScriptPath}}<script src="{{.Site.BasePath}}/{{.Site.ClientScriptPath}}" defer></script>{{end}}
  {{if .Site.HeadExtra}}{{.Site.HeadExtra | safeHTML}}{{end}}
</head>
<body class="lp-body{{if eq .Site.Theme.NavStyle "bottom"}} lp-body--bottom-nav{{end}}">
  {{if eq .Site.Theme.NavStyle "glassy"}}<div class="lp-nav-placeholder"></div>{{end}}
  <nav class="lp-nav" aria-label="Main navigation" data-nav-style="{{.Site.Theme.NavStyle}}"{{if .Site.Everything}} data-everything="true"{{end}}>
    <div class="lp-nav-container">
      {{if eq .Site.Theme.NavStyle "bottom"}}
      <div class="lp-dock-home-group">
      <a class="lp-dock-home" href="{{.Site.BasePath}}/" aria-label="{{if .Site.Title}}{{.Site.Title}} — {{end}}Home" title="{{if .Site.Title}}{{.Site.Title}} — {{end}}Home"{{if eq .CurrentPath "/"}} aria-current="page"{{end}}>
        <svg class="lp-dock-home-icon" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3 10 9-7 9 7v10a1 1 0 0 1-1 1h-5v-7H9v7H4a1 1 0 0 1-1-1Z"/></svg>
      </a>
      </div>
      {{end}}
      <div class="lp-nav-brand">
        {{if ne .Site.Theme.NavStyle "bottom"}}<a class="lp-nav-title" title="{{.Site.Title}}" href="{{.Site.BasePath}}/">{{.Site.Title}}</a>{{end}}
        <div class="lp-nav-actions">
          {{if .Site.Search}}<button class="lp-search-toggle" aria-label="Search" title="Search (⌘K)">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="11" cy="11" r="6"></circle>
              <line x1="21" y1="21" x2="15.5" y2="15.5"></line>
            </svg>
          </button>{{end}}
          <button class="lp-nav-menu-toggle" aria-label="Site menu" aria-expanded="false" aria-controls="lp-nav-tools">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
              <path d="M4 6h16M4 12h16M4 18h16"></path>
            </svg>
          </button>
          <div class="lp-nav-tools" id="lp-nav-tools" role="group" aria-label="Site menu">
            <div class="lp-nav-menu-links" role="group" aria-label="Sections"></div>
            {{if .Site.RSS}}<a href="{{.Site.BasePath}}/feed.xml" class="lp-rss-link" aria-label="RSS feed" title="RSS feed" target="_blank">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M4 11a9 9 0 0 1 9 9"></path>
                <path d="M4 4a16 16 0 0 1 16 16"></path>
                <circle cx="5" cy="19" r="1"></circle>
              </svg>
              <span class="lp-nav-tool-label">RSS feed</span>
            </a>{{end}}
            {{if .Site.Graph}}<button class="lp-graph-toggle" aria-label="Open knowledge graph" title="Explore graph">
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="6" cy="6" r="3"></circle>
                <circle cx="18" cy="6" r="3"></circle>
                <circle cx="6" cy="18" r="3"></circle>
                <circle cx="18" cy="18" r="3"></circle>
                <line x1="8.5" y1="7.5" x2="15.5" y2="16.5"></line>
                <line x1="8.5" y1="16.5" x2="15.5" y2="7.5"></line>
              </svg>
              <span class="lp-nav-tool-label">Knowledge graph</span>
            </button>{{end}}
            <button class="lp-theme-toggle" aria-label="Change theme" title="Change theme">
              <svg class="lp-theme-icon lp-theme-icon-system" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect x="3" y="4" width="18" height="13" rx="2"></rect>
                <line x1="8" y1="21" x2="16" y2="21"></line>
                <line x1="12" y1="17" x2="12" y2="21"></line>
              </svg>
              <svg class="lp-theme-icon lp-theme-icon-light" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="12" cy="12" r="5"></circle>
                <line x1="12" y1="1" x2="12" y2="3"></line>
                <line x1="12" y1="21" x2="12" y2="23"></line>
                <line x1="4.22" y1="4.22" x2="5.64" y2="5.64"></line>
                <line x1="18.36" y1="18.36" x2="19.78" y2="19.78"></line>
                <line x1="1" y1="12" x2="3" y2="12"></line>
                <line x1="21" y1="12" x2="23" y2="12"></line>
                <line x1="4.22" y1="19.78" x2="5.64" y2="18.36"></line>
                <line x1="18.36" y1="5.64" x2="19.78" y2="4.22"></line>
              </svg>
              <svg class="lp-theme-icon lp-theme-icon-dark" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"></path>
              </svg>
              <span class="lp-nav-tool-label">Auto</span>
            </button>
          </div>
        </div>
      </div>
      {{if .Site.Everything}}
      <div class="lp-section-nav">
        <details class="lp-section-picker">
          <summary>Everything <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></summary>
          <div class="lp-section-menu">
            <a class="lp-nav-link{{if eq .CurrentPath "/everything/"}} lp-nav-link--active{{end}}" href="{{.Site.BasePath}}/everything/"{{if eq .CurrentPath "/everything/"}} aria-current="page"{{end}}>Everything</a>
        {{range .Site.Nav}}
        {{if .External}}<a class="lp-nav-link lp-nav-link--external" href="{{.Path}}" target="_blank" rel="noopener">{{.Label}}</a>{{else}}<a class="lp-nav-link{{if navActive $.CurrentPath .Path}} lp-nav-link--active lp-nav-active-{{$.Site.Theme.NavActiveStyle}}{{end}}" href="{{$.Site.BasePath}}{{.Path}}"{{if and $.Site.Everything (navActive $.CurrentPath .Path)}} aria-current="page"{{end}}>{{.Label}}</a>{{end}}
        {{end}}
          </div>
        </details>
      <div class="lp-nav-links">
        {{range .Site.Nav}}
        {{if .External}}<a class="lp-nav-link lp-nav-link--external" href="{{.Path}}" target="_blank" rel="noopener">{{.Label}}</a>{{else}}<a class="lp-nav-link{{if navActive $.CurrentPath .Path}} lp-nav-link--active lp-nav-active-{{$.Site.Theme.NavActiveStyle}}{{end}}" href="{{$.Site.BasePath}}{{.Path}}"{{if and $.Site.Everything (navActive $.CurrentPath .Path)}} aria-current="page"{{end}}>{{.Label}}</a>{{end}}
        {{end}}
      </div>
      </div>
      {{else}}
      <div class="lp-nav-links">
        {{range .Site.Nav}}
        {{if .External}}<a class="lp-nav-link lp-nav-link--external" href="{{.Path}}" target="_blank" rel="noopener">{{.Label}}</a>{{else}}<a class="lp-nav-link{{if navActive $.CurrentPath .Path}} lp-nav-link--active lp-nav-active-{{$.Site.Theme.NavActiveStyle}}{{end}}" href="{{$.Site.BasePath}}{{.Path}}"{{if and $.Site.Everything (navActive $.CurrentPath .Path)}} aria-current="page"{{end}}>{{.Label}}</a>{{end}}
        {{end}}
      </div>
      {{end}}
    </div>
  </nav>
  <main class="lp-main">
    {{block "content" .}}{{end}}
  </main>
  <footer class="lp-footer">
    {{if .Site.Footer}}<span class="lp-footer-text">{{.Site.Footer | footerText}}</span>{{else if .Site.Author}}<span class="lp-footer-text">&copy; {{.Site.Author}}. All rights reserved.</span>{{else if and (eq .Site.CopyrightFallback "title") .Site.Title}}<span class="lp-footer-text">&copy; {{.Site.Title}}. All rights reserved.</span>{{end}}
    {{if not .Site.HideGeneratorCredit}}{{if .Site.FooterAttribution}}<span class="lp-footer-text">Grown with {{if .Site.FooterAttribution.URL}}<a href="{{.Site.FooterAttribution.URL}}" target="_blank" rel="noopener noreferrer">{{.Site.FooterAttribution.Name}}</a>{{else}}{{.Site.FooterAttribution.Name}}{{end}}</span>
    {{else}}<span class="lp-footer-text">Grown with <a href="https://leafpress.in" target="_blank" rel="noopener noreferrer">leafpress</a></span>{{end}}{{end}}
  </footer>

  {{if .Site.Graph}}<!-- Graph Overlay -->
  <div class="lp-graph-overlay" id="lp-graph-overlay" aria-hidden="true">
    <div class="lp-graph-backdrop"></div>
    <div class="lp-graph-panel" role="dialog" aria-modal="true" aria-label="Knowledge Graph" data-current-slug="{{block "currentSlug" .}}{{end}}">
      <button class="lp-graph-close" aria-label="Close graph">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="18" y1="6" x2="6" y2="18"></line>
          <line x1="6" y1="6" x2="18" y2="18"></line>
        </svg>
      </button>
      <div class="lp-graph-panel-body" id="lp-graph-panel-body"></div>
      <p class="lp-graph-help" id="lp-graph-help">Use arrow keys to move. Press Enter or Space to select, then again to open.</p>
    </div>
  </div>{{end}}

  {{if .Site.Search}}<!-- Search Overlay -->
  <div class="lp-search-overlay" id="lp-search-overlay" aria-hidden="true">
    <div class="lp-search-backdrop"></div>
    <div class="lp-search-panel" role="dialog" aria-modal="true" aria-label="Search">
      <div class="lp-search-header">
        <svg class="lp-search-icon" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="11" cy="11" r="6"></circle>
          <line x1="21" y1="21" x2="15.5" y2="15.5"></line>
        </svg>
        <input type="text" class="lp-search-input" id="lp-search-input" aria-label="Search pages" placeholder="Search pages..." autocomplete="off">
        <kbd class="lp-search-kbd">ESC</kbd>
        <button class="lp-search-close" aria-label="Close search">
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <line x1="18" y1="6" x2="6" y2="18"></line>
            <line x1="6" y1="6" x2="18" y2="18"></line>
          </svg>
        </button>
      </div>
      <div class="lp-search-results" id="lp-search-results"></div>
    </div>
  </div>{{end}}

  {{block "pageOverlays" .}}{{end}}

  {{if not .Site.ClientScriptPath}}<script>{{template "clientScriptMain" .}}</script>
  <script>{{template "clientScriptMermaid" .}}</script>{{end}}
  {{define "clientScriptMain"}}
    // Base path for asset loading (supports GitHub Pages subdirectory hosting)
    var LP_BASE_PATH = '{{.Site.BasePath}}';

    // Theme switching
    var themeMediaQuery = window.matchMedia('(prefers-color-scheme: dark)');
    var themePreference = document.documentElement.getAttribute('data-theme-preference') || 'system';

    function getSystemTheme() {
      return themeMediaQuery.matches ? 'dark' : 'light';
    }

    function getEffectiveTheme(preference) {
      return preference === 'system' ? getSystemTheme() : preference;
    }

    function getNextThemePreference() {
      var target = getEffectiveTheme(themePreference) === 'dark' ? 'light' : 'dark';
      // Returning to the OS appearance resumes following it. Only a click
      // clears an override; OS changes must preserve an explicit preference.
      return target === getSystemTheme() ? 'system' : target;
    }

    function updateThemeToggle() {
      var themeToggle = document.querySelector('.lp-theme-toggle');
      if (!themeToggle) return;

      var nextPreference = getNextThemePreference();

      var label = 'Switch to ' + getEffectiveTheme(nextPreference) + ' theme';
      themeToggle.setAttribute('aria-label', label);
      themeToggle.setAttribute('title', label);
      var stateLabel = themeToggle.querySelector('.lp-nav-tool-label');
      if (stateLabel) {
        stateLabel.textContent = themePreference === 'system' ? 'Auto'
          : themePreference === 'dark' ? 'Dark' : 'Light';
      }
    }

    function updateGraphTheme() {
      var graphBody = document.getElementById('lp-graph-panel-body');
      if (!graphBody || !graphBody.querySelector('svg')) return;

      var textColor = getComputedStyle(document.documentElement).getPropertyValue('--lp-text').trim();
      var accentColor = getComputedStyle(document.documentElement).getPropertyValue('--lp-accent').trim();
      graphBody.querySelectorAll('.lp-graph-label').forEach(function(label) {
        label.style.fill = textColor;
      });
      graphBody.querySelectorAll('.lp-graph-node').forEach(function(node) {
        node.setAttribute('fill', accentColor);
      });
    }

    function applyThemePreference(preference) {
      themePreference = preference;
      var theme = getEffectiveTheme(preference);
      document.documentElement.setAttribute('data-theme-preference', preference);
      document.documentElement.setAttribute('data-theme', theme);
      updateThemeToggle();
      updateGraphTheme();
      // Diagrams and other theme-aware widgets re-render on this event.
      document.dispatchEvent(new CustomEvent('lp:themechange', { detail: { theme: theme } }));
    }

    function storeThemePreference(preference) {
      try {
        if (preference === 'system') {
          localStorage.removeItem('theme');
        } else {
          localStorage.setItem('theme', preference);
        }
      } catch (error) {
        // Keep theme switching functional even when storage is unavailable.
      }
    }

    function handleSystemThemeChange() {
      if (themePreference === 'system') {
        applyThemePreference('system');
      } else {
        updateThemeToggle();
      }
    }

    if (themeMediaQuery.addEventListener) {
      themeMediaQuery.addEventListener('change', handleSystemThemeChange);
    } else if (themeMediaQuery.addListener) {
      // Safari before 14 uses the legacy MediaQueryList listener API.
      themeMediaQuery.addListener(handleSystemThemeChange);
    }

    window.addEventListener('storage', function(event) {
      if (event.key !== 'theme' && event.key !== null) return;
      var preference = event.newValue === 'light' || event.newValue === 'dark'
        ? event.newValue
        : 'system';
      applyThemePreference(preference);
    });

    // Add copy buttons to code blocks
    document.addEventListener('DOMContentLoaded', function() {
      // Theme toggle
      var themeToggle = document.querySelector('.lp-theme-toggle');
      if (themeToggle) {
        updateThemeToggle();
        themeToggle.addEventListener('click', function() {
          var nextPreference = getNextThemePreference();
          storeThemePreference(nextPreference);
          applyThemePreference(nextPreference);
        });
      }

      // Mobile reader tools use a disclosure with ordinary links and buttons.
      var nav = document.querySelector('.lp-nav');
      var navMenuToggle = document.querySelector('.lp-nav-menu-toggle');
      var navTools = document.querySelector('.lp-nav-tools');
      var mobileNav = window.matchMedia('(max-width: 768px)');
      function closeNavTools(restoreFocus) {
        navMenuToggle.setAttribute('aria-expanded', 'false');
        navTools.classList.remove('lp-nav-tools--open');
        if (restoreFocus) navMenuToggle.focus();
      }
      navMenuToggle.addEventListener('click', function() {
        var open = navMenuToggle.getAttribute('aria-expanded') !== 'true';
        if (open && !nav.hasAttribute('data-everything')) {
          var menuLinks = navTools.querySelector('.lp-nav-menu-links');
          menuLinks.replaceChildren();
          nav.querySelectorAll('.lp-nav-links a').forEach(function(link) {
            var item = link.cloneNode(true);
            item.removeAttribute('id');
            item.className = 'lp-nav-menu-link';
            if (link.classList.contains('lp-nav-link--active')) item.setAttribute('aria-current', 'page');
            menuLinks.appendChild(item);
          });
        }
        // Safari does not focus buttons on pointer activation. Keep focus in
        // the disclosure so its focusout handler does not immediately close it.
        navMenuToggle.focus();
        navMenuToggle.setAttribute('aria-expanded', String(open));
        navTools.classList.toggle('lp-nav-tools--open', open);
      });
      document.addEventListener('click', function(event) {
        if (!navTools.contains(event.target) && !navMenuToggle.contains(event.target)) {
          closeNavTools(false);
        }
      });
      document.addEventListener('keydown', function(event) {
        if (event.key === 'Escape' && navMenuToggle.getAttribute('aria-expanded') === 'true') {
          closeNavTools(true);
        }
      });
      nav.addEventListener('focusout', function() {
        requestAnimationFrame(function() {
          // Safari can briefly focus body between pointerdown and click on a
          // button. Let the click handler finish before hiding its target.
          var focused = document.activeElement;
          if (focused !== document.body && focused !== navMenuToggle && !navTools.contains(focused)) {
            closeNavTools(false);
          }
        });
      });
      navTools.addEventListener('click', function(event) {
        if (navMenuToggle.getAttribute('aria-expanded') === 'true' && event.target.closest('a, button')) {
          closeNavTools(true);
        }
      });
      window.addEventListener('resize', function() {
        var focusHidden = mobileNav.matches && navTools.contains(document.activeElement);
        closeNavTools(focusHidden);
      });

      // All destinations are present in the native disclosure even without JS.
      // Measure actual labels rather than guessing a link count at build time.
      var sectionPicker = nav.querySelector('.lp-section-picker');
      var sectionNav = nav.querySelector('.lp-section-nav');
      var shortcuts = sectionNav ? sectionNav.querySelector('.lp-nav-links') : null;
      var navigationFitFrame = 0;
      function scheduleNavigationFit() {
        if (navigationFitFrame) return;
        navigationFitFrame = requestAnimationFrame(function() {
          navigationFitFrame = 0;
          fitNavigation();
        });
      }
      function fitNavigation() {
        if (!sectionNav) return;
        var bottomDock = nav.getAttribute('data-nav-style') === 'bottom';
        var compactDock = bottomDock && window.matchMedia('(min-width: 769px) and (pointer: fine)').matches;
        // Fit against the maximum available width before shrinking to the
        // visible contents. This prevents previously hidden links from
        // remaining hidden simply because the dock became narrower.
        if (bottomDock) nav.style.removeProperty('width');
        var links = Array.from(shortcuts.children);
        links.forEach(function(link) { link.hidden = false; });
        var gap = parseFloat(getComputedStyle(shortcuts).columnGap) || 0;
        var available = sectionNav.clientWidth - sectionPicker.getBoundingClientRect().width - 12;
        var used = 0;
        var full = false;
        links.forEach(function(link) {
          var width = link.getBoundingClientRect().width;
          used += width + (used ? gap : 0);
          full = full || used > available;
          if (full && link.contains(document.activeElement)) sectionPicker.querySelector('summary').focus();
          link.hidden = full;
        });
        if (compactDock) {
          var shown = links.filter(function(link) { return !link.hidden; });
          var sectionWidth = sectionPicker.getBoundingClientRect().width;
          if (shown.length) {
            sectionWidth += 12 + shown.reduce(function(total, link) { return total + link.getBoundingClientRect().width; }, 0) + gap * (shown.length - 1);
          }
          var containerStyle = getComputedStyle(nav.querySelector('.lp-nav-container'));
          var navStyle = getComputedStyle(nav);
          var width = nav.querySelector('.lp-dock-home-group').getBoundingClientRect().width
            + sectionWidth + nav.querySelector('.lp-nav-actions').getBoundingClientRect().width
            + 2 * (parseFloat(containerStyle.columnGap) || 0)
            + parseFloat(containerStyle.paddingLeft) + parseFloat(containerStyle.paddingRight)
            + parseFloat(navStyle.paddingLeft) + parseFloat(navStyle.paddingRight)
            + parseFloat(navStyle.borderLeftWidth) + parseFloat(navStyle.borderRightWidth);
          nav.style.width = Math.ceil(Math.min(width, nav.getBoundingClientRect().width)) + 'px';
        }
      }
      if (sectionPicker) {
        sectionPicker.addEventListener('toggle', function() {
          if (sectionPicker.open) closeNavTools(false);
        });
        navMenuToggle.addEventListener('click', function() { sectionPicker.open = false; });
        document.addEventListener('click', function(event) {
          if (!sectionPicker.contains(event.target)) sectionPicker.open = false;
        });
        sectionPicker.addEventListener('keydown', function(event) {
          if (event.key === 'Escape') {
            sectionPicker.open = false;
            sectionPicker.querySelector('summary').focus();
          }
        });
        sectionPicker.addEventListener('focusout', function() {
          requestAnimationFrame(function() {
            if (!sectionPicker.contains(document.activeElement)) sectionPicker.open = false;
          });
        });
        // Grid owns placement; keep DOM/tab order aligned with the visual row.
        var actions = nav.querySelector('.lp-nav-actions');
        var container = nav.querySelector('.lp-nav-container');
        container.appendChild(actions);
        var search = actions.querySelector('.lp-search-toggle');
        if (search) navTools.insertBefore(search, navTools.querySelector('.lp-theme-toggle'));
        // Search stays visible when other tools move into their small-screen disclosure.
        function placeSearch() {
          if (!search) return;
          if (window.matchMedia('(max-width: 420px)').matches) actions.insertBefore(search, navMenuToggle);
          else navTools.insertBefore(search, navTools.querySelector('.lp-theme-toggle'));
        }
        placeSearch();
        window.addEventListener('resize', placeSearch);
        fitNavigation();
        if (window.ResizeObserver) new ResizeObserver(scheduleNavigationFit).observe(sectionNav);
        window.addEventListener('resize', fitNavigation);
        if (document.fonts) document.fonts.ready.then(fitNavigation);
      }

      // Keep normal-flow spacing separate from the floating bar's dimensions.
      var navPlaceholder = document.querySelector('.lp-nav-placeholder');
      var navThreshold = 0;
      var navFrame = 0;
      function measureNav() {
        if (nav.getAttribute('data-nav-style') === 'bottom') {
          document.documentElement.style.setProperty('--lp-bottom-nav-height', Math.ceil(nav.getBoundingClientRect().height) + 'px');
          document.documentElement.style.setProperty('--lp-nav-offset', '16px');
          return;
        }
        var wasPill = nav.classList.contains('lp-nav--pill');
        nav.classList.remove('lp-nav--pill');
        var style = getComputedStyle(nav);
        var naturalHeight = nav.getBoundingClientRect().height;
        var naturalSpace = naturalHeight + (parseFloat(style.marginTop) || 0) + (parseFloat(style.marginBottom) || 0);
        var alwaysFixed = style.position === 'fixed';
        if (alwaysFixed) naturalSpace = naturalHeight + (parseFloat(style.top) || 0);
        var offset = style.position === 'sticky' ? naturalHeight + (parseFloat(style.top) || 0) : 0;
        navThreshold = naturalSpace;
        if (navPlaceholder) {
          nav.classList.add('lp-nav--pill');
          var floatingStyle = getComputedStyle(nav);
          var floatingSpace = nav.getBoundingClientRect().height + (parseFloat(floatingStyle.top) || 0);
          offset = Math.max(offset, floatingSpace);
          navPlaceholder.style.height = naturalSpace + 'px';
        }
        nav.classList.toggle('lp-nav--pill', wasPill);
        document.documentElement.style.setProperty('--lp-nav-offset', Math.ceil(offset + 16) + 'px');
        updateNavScroll();
      }
      function updateNavScroll() {
        if (!navPlaceholder) return;
        var floating = window.scrollY > (mobileNav.matches ? 8 : navThreshold);
        nav.classList.toggle('lp-nav--pill', floating);
        navPlaceholder.classList.toggle('lp-nav-placeholder--active', floating);
      }
      function scheduleNavMeasurement() {
        if (navFrame) return;
        navFrame = requestAnimationFrame(function() {
          navFrame = 0;
          measureNav();
        });
      }
      measureNav();
      if (window.ResizeObserver) new ResizeObserver(scheduleNavMeasurement).observe(nav, { box: 'border-box' });
      window.addEventListener('resize', scheduleNavMeasurement);
      window.addEventListener('scroll', updateNavScroll, { passive: true });

      if (nav.getAttribute('data-nav-style') === 'bottom') {
        var dockPreviousY = Math.max(0, window.scrollY);
        var dockDirection = 0;
        var dockTravel = 0;
        function revealDock() {
          nav.classList.remove('lp-nav--scroll-hidden');
          nav.removeAttribute('inert');
          nav.removeAttribute('aria-hidden');
          dockDirection = 0;
          dockTravel = 0;
        }
        function updateDockScroll() {
          var maxY = Math.max(0, document.documentElement.scrollHeight - window.innerHeight);
          var y = Math.min(maxY, Math.max(0, window.scrollY));
          var delta = y - dockPreviousY;
          dockPreviousY = y;
          if ((initialHash && !readerInteracted) || y <= 4 || y >= maxY - 4 || nav.contains(document.activeElement) ||
              nav.querySelector('details[open], .lp-nav-tools--open') ||
              document.querySelector('.lp-search-overlay--open, .lp-graph-overlay--open')) {
            revealDock();
            return;
          }
          if (!delta) return;
          var direction = delta > 0 ? 1 : -1;
          dockTravel = direction === dockDirection ? dockTravel + Math.abs(delta) : Math.abs(delta);
          dockDirection = direction;
          if (dockTravel < 120) return;
          if (direction < 0) {
            revealDock();
          } else {
            nav.classList.add('lp-nav--scroll-hidden');
            nav.setAttribute('inert', '');
            nav.setAttribute('aria-hidden', 'true');
          }
        }
        window.addEventListener('scroll', updateDockScroll, { passive: true });
        window.addEventListener('resize', function() {
          dockPreviousY = Math.max(0, window.scrollY);
          revealDock();
        });
        // Restore navigation before the browser resolves keyboard focus.
        document.addEventListener('keydown', function(event) {
          if (event.key === 'Tab') revealDock();
        }, true);
        nav.addEventListener('focusin', revealDock);
      }

      // A direct fragment URL may be positioned before fonts and nav settle.
      // Stop correcting it as soon as the reader interacts with the page.
      var initialHash = window.location.hash;
      var readerInteracted = false;
      ['pointerdown', 'touchstart', 'wheel', 'keydown'].forEach(function(type) {
        window.addEventListener(type, function() { readerInteracted = true; }, { once: true, passive: true });
      });
      function alignInitialFragment() {
        measureNav();
        if (!initialHash || readerInteracted || window.location.hash !== initialHash) return;
        var target;
        try { target = document.getElementById(decodeURIComponent(initialHash.slice(1))); } catch (error) { return; }
        if (target) target.scrollIntoView();
      }
      window.addEventListener('load', alignInitialFragment);
      if (document.fonts) document.fonts.ready.then(alignInitialFragment);

      // Copy buttons
      document.querySelectorAll('pre > code').forEach(function(code) {
        if (code.closest('.mermaid') || code.classList.contains('language-mermaid')) return;
        var pre = code.parentElement;
        if (pre.querySelector('.lp-copy-button')) return;
        var button = document.createElement('button');
        button.type = 'button';
        button.className = 'lp-copy-button';
        button.textContent = 'Copy';
        button.setAttribute('aria-label', 'Copy code to clipboard');

        button.addEventListener('click', function() {
          navigator.clipboard.writeText(code.textContent).then(function() {
            button.textContent = 'Copied!';
            setTimeout(function() {
              button.textContent = 'Copy';
            }, 2000);
          }).catch(function() {
            button.textContent = 'Failed';
            setTimeout(function() {
              button.textContent = 'Copy';
            }, 2000);
          });
        });

        pre.style.position = 'relative';
        pre.appendChild(button);
      });

      {{if .Site.Sharing}}// Page sharing
      (function() {
        var actions = document.querySelector('.lp-share-actions');
        if (!actions) return;

        var copyBtn = actions.querySelector('.lp-share-copy-button');
        var status = actions.querySelector('.lp-share-status');
        var nativeBtn = actions.querySelector('.lp-share-native');
        var nativeShareAvailable = typeof navigator.share === 'function' && window.isSecureContext;
        var resetTimer = null;

        function pageDetails() {
          var canonical = document.querySelector('link[rel="canonical"]');
          var description = document.querySelector('meta[name="description"]');
          var url = canonical && canonical.href ? canonical.href : window.location.href.split('#')[0];
          return {
            title: document.querySelector('.lp-title').textContent.trim(),
            text: description ? description.content : '',
            url: url
          };
        }

        function setStatus(message) {
          clearTimeout(resetTimer);
          status.textContent = message;
          status.classList.toggle('lp-share-status--visible', Boolean(message));
          if (message) {
            resetTimer = setTimeout(function() {
              status.textContent = '';
              status.classList.remove('lp-share-status--visible');
            }, 2000);
          }
        }

        function copyTextFallback(value) {
          return new Promise(function(resolve, reject) {
            var previouslyFocused = document.activeElement;
            var fallback = document.createElement('textarea');
            fallback.value = value;
            fallback.setAttribute('readonly', '');
            fallback.style.position = 'fixed';
            fallback.style.opacity = '0';
            document.body.appendChild(fallback);
            fallback.select();
            try {
              if (!document.execCommand('copy')) throw new Error('Copy command failed');
              resolve();
            } catch (error) {
              reject(error);
            } finally {
              fallback.remove();
              if (previouslyFocused && typeof previouslyFocused.focus === 'function') {
                previouslyFocused.focus();
              }
            }
          });
        }

        function copyText(value) {
          if (navigator.clipboard && window.isSecureContext) {
            return navigator.clipboard.writeText(value).catch(function() {
              return copyTextFallback(value);
            });
          }
          return copyTextFallback(value);
        }

        copyBtn.addEventListener('click', function() {
          copyText(pageDetails().url).then(function() {
            setStatus('Link copied.');
          }).catch(function() {
            setStatus('Unable to copy link.');
          });
        });

        if (nativeShareAvailable) {
          nativeBtn.hidden = false;
          nativeBtn.addEventListener('click', function() {
            navigator.share(pageDetails()).catch(function(error) {
              if (error.name !== 'AbortError') setStatus('Sharing is unavailable right now.');
            });
          });
        }
      })();{{end}}
      {{if or .Site.Graph .Site.Search}}
      // Search results change while the dialog is open. Recompute the tab
      // order on each keypress so new links and the mobile close button count.
      var activeDialog = null;
      function openDialog(overlay, openClass, focusTarget, trigger) {
        if (activeDialog) return false;
        var background = Array.from(document.querySelectorAll('body > nav, body > main, body > footer'))
          .filter(function(el) { return !el.inert; });
        activeDialog = {
          overlay: overlay, openClass: openClass, trigger: trigger,
          background: background, overflow: document.body.style.overflow
        };
        closeNavTools(false);
        overlay.classList.add(openClass);
        overlay.setAttribute('aria-hidden', 'false');
        document.body.style.overflow = 'hidden';
        focusTarget.focus();
        background.forEach(function(el) { el.inert = true; });
        return true;
      }

      function closeDialog() {
        var dialog = activeDialog;
        if (!dialog) return;
        activeDialog = null;
        dialog.background.forEach(function(el) { el.inert = false; });
        document.body.style.overflow = dialog.overflow;
        dialog.overlay.classList.remove(dialog.openClass);
        // Opening a dialog can close the Everything picker or mobile menu.
        // Return to the disclosure if the original control is now hidden.
        var picker = dialog.trigger.closest('details:not([open])');
        var summary = picker && picker.querySelector('summary');
        [dialog.trigger, summary, navMenuToggle, nav.querySelector('a[href]')].some(function(target) {
          if (!target || !target.getClientRects().length) return false;
          target.focus({ preventScroll: true });
          return document.activeElement === target;
        });
        dialog.overlay.setAttribute('aria-hidden', 'true');
      }

      document.addEventListener('keydown', function(event) {
        if (!activeDialog) return;
        if (event.key === 'Escape') {
          event.preventDefault();
          closeDialog();
          return;
        }
        if (event.key !== 'Tab') return;
        var controls = Array.from(activeDialog.overlay.querySelectorAll('input, button, a[href], [tabindex]'))
          .filter(function(el) { return el.tabIndex >= 0 && !el.disabled && el.getClientRects().length; });
        event.preventDefault();
        if (!controls.length) return;
        var index = controls.indexOf(document.activeElement);
        if (index === -1 && event.shiftKey) index = 0;
        var next = index + (event.shiftKey ? -1 : 1);
        controls[(next + controls.length) % controls.length].focus();
      });
      {{end}}
      {{if .Site.Graph}}
      // Graph Overlay
      (function() {
        var overlay = document.getElementById('lp-graph-overlay');
        var panel = overlay.querySelector('.lp-graph-panel');
        var graphBody = document.getElementById('lp-graph-panel-body');
        var toggleBtn = document.querySelector('.lp-graph-toggle');
        var closeBtn = overlay.querySelector('.lp-graph-close');
        var backdrop = overlay.querySelector('.lp-graph-backdrop');
        var currentSlug = panel.getAttribute('data-current-slug') || '';
        var graphRequested = false;

        function openGraph() {
          if (!openDialog(overlay, 'lp-graph-overlay--open', closeBtn, toggleBtn)) return;

          // Reopening during a slow fetch must not create a second set of controls.
          if (graphRequested) return;
          graphRequested = true;
          fetch(LP_BASE_PATH + '/graph.json')
            .then(function(r) { return r.json(); })
            .then(renderGraph, function() { graphRequested = false; });
        }

        toggleBtn.addEventListener('click', openGraph);
        closeBtn.addEventListener('click', closeDialog);
        backdrop.addEventListener('click', closeDialog);

        function renderGraph(data) {
          var width = graphBody.offsetWidth;
          var height = graphBody.offsetHeight;

          var svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
          svg.setAttribute('width', width);
          svg.setAttribute('height', height);
          svg.setAttribute('viewBox', '0 0 ' + width + ' ' + height);
          graphBody.appendChild(svg);

          // Pass 1: Group nodes by primary tag for initial placement
          var tagGroups = new Map();
          var untaggedNodes = [];
          data.nodes.forEach(function(d) {
            var primaryTag = (d.tags && d.tags.length > 0) ? d.tags[0] : null;
            if (primaryTag) {
              if (!tagGroups.has(primaryTag)) tagGroups.set(primaryTag, []);
              tagGroups.get(primaryTag).push(d);
            } else {
              untaggedNodes.push(d);
            }
          });

          // Assign positions by tag group (arrange in sectors around center)
          var tagNames = Array.from(tagGroups.keys());
          var numGroups = tagNames.length;
          var centerX = width / 2;
          var centerY = height / 2;
          var radius = Math.min(width, height) * 0.3;

          var nodes = [];
          tagNames.forEach(function(tag, groupIndex) {
            var angle = (2 * Math.PI * groupIndex) / numGroups;
            var groupCenterX = centerX + radius * Math.cos(angle);
            var groupCenterY = centerY + radius * Math.sin(angle);
            var groupNodes = tagGroups.get(tag);

            groupNodes.forEach(function(d, i) {
              // Spread nodes within group
              var spread = 50;
              var offsetAngle = (2 * Math.PI * i) / groupNodes.length;
              nodes.push({
                id: d.id,
                title: d.title,
                url: d.url,
                tags: d.tags || [],
                x: groupCenterX + spread * Math.cos(offsetAngle) * (0.5 + Math.random() * 0.5),
                y: groupCenterY + spread * Math.sin(offsetAngle) * (0.5 + Math.random() * 0.5),
                vx: 0,
                vy: 0
              });
            });
          });

          // Untagged nodes go near center with some randomness
          untaggedNodes.forEach(function(d) {
            nodes.push({
              id: d.id,
              title: d.title,
              url: d.url,
              tags: d.tags || [],
              x: centerX + (Math.random() - 0.5) * 100,
              y: centerY + (Math.random() - 0.5) * 100,
              vx: 0,
              vy: 0
            });
          });

          var nodeMap = new Map();
          nodes.forEach(function(n) { nodeMap.set(n.id, n); });

          var links = [];
          data.edges.forEach(function(edge) {
            var source = nodeMap.get(edge.source);
            var target = nodeMap.get(edge.target);
            if (source && target) {
              links.push({ source: source, target: target });
            }
          });

          // Calculate node degrees and build adjacency list for clustering
          nodes.forEach(function(n) {
            n.degree = 0;
            n.neighbors = [];
            n.neighborIds = new Set();
            n.tagSet = new Set(n.tags);
          });
          links.forEach(function(link) {
            link.source.degree++;
            link.target.degree++;
            link.source.neighbors.push(link.target);
            link.target.neighbors.push(link.source);
            link.source.neighborIds.add(link.target.id);
            link.target.neighborIds.add(link.source.id);
          });
          nodes.forEach(function(node) {
            node.clusterIds = new Set();
            node.neighbors.forEach(function(neighbor) {
              neighbor.neighbors.forEach(function(candidate) {
                if (candidate !== node && !node.neighborIds.has(candidate.id)) {
                  node.clusterIds.add(candidate.id);
                }
              });
            });
          });
          var attractionTagGroups = new Map();
          nodes.forEach(function(node) {
            node.tags.forEach(function(tag) {
              if (!attractionTagGroups.has(tag)) attractionTagGroups.set(tag, []);
              attractionTagGroups.get(tag).push(node);
            });
          });
          var maxDegree = Math.max.apply(null, nodes.map(function(n) { return n.degree; })) || 1;

          // Check if two nodes share neighbors (for clustering)
          function shareNeighbors(a, b) {
            return a.clusterIds.has(b.id);
          }

          // Check if two nodes are directly connected
          function areConnected(a, b) {
            return a.neighborIds.has(b.id);
          }

          // Count shared tags between two nodes (for tag-based clustering)
          function sharedTagCount(a, b) {
            var count = 0;
            var smaller = a.tagSet.size < b.tagSet.size ? a.tagSet : b.tagSet;
            var larger = smaller === a.tagSet ? b.tagSet : a.tagSet;
            smaller.forEach(function(tag) {
              if (larger.has(tag)) count++;
            });
            return count;
          }

          // Centrality score: normalized degree (0-1)
          function getCentrality(node) {
            return node.degree / maxDegree;
          }

          var linkGroup = document.createElementNS('http://www.w3.org/2000/svg', 'g');
          svg.appendChild(linkGroup);

          var nodeGroup = document.createElementNS('http://www.w3.org/2000/svg', 'g');
          nodeGroup.setAttribute('role', 'toolbar');
          nodeGroup.setAttribute('aria-label', 'Graph nodes');
          nodeGroup.setAttribute('aria-describedby', 'lp-graph-help');
          svg.appendChild(nodeGroup);

          var labelGroup = document.createElementNS('http://www.w3.org/2000/svg', 'g');
          labelGroup.setAttribute('aria-hidden', 'true');
          svg.appendChild(labelGroup);

          var accentColor = getComputedStyle(document.documentElement).getPropertyValue('--lp-accent').trim();

          links.forEach(function(link) {
            var line = document.createElementNS('http://www.w3.org/2000/svg', 'line');
            line.setAttribute('class', 'lp-graph-link');
            linkGroup.appendChild(line);
            link.element = line;
          });

          // Keep one node in the dialog's tab order, even for large graphs.
          var tabStop = nodeMap.get(currentSlug) || nodes[0];
          var focusedNode = null;
          var selectedNode = null;

          function setTabStop(node) {
            if (tabStop === node) return;
            tabStop.element.setAttribute('tabindex', '-1');
            tabStop = node;
            node.element.setAttribute('tabindex', '0');
          }

          function selectNode(node) {
            if (selectedNode) selectedNode.element.setAttribute('aria-pressed', 'false');
            selectedNode = node;
            if (node) node.element.setAttribute('aria-pressed', 'true');
            highlightConnections(node || focusedNode);
          }

          function activateNode(node) {
            if (selectedNode === node) {
              window.location.href = node.url || '/';
              return;
            }
            setTabStop(node);
            selectNode(node);
          }

          // Node opacity based on link density (degree)
          function getNodeOpacity(degree) {
            // More connections = more opaque (0.15 to 1.0 for better contrast)
            return 0.15 + (degree / maxDegree) * 0.85;
          }

          nodes.forEach(function(node, index) {
            var circle = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
            circle.setAttribute('class', 'lp-graph-node');
            circle.setAttribute('role', 'button');
            circle.setAttribute('aria-label', node.title || 'Home');
            circle.setAttribute('aria-pressed', 'false');
            circle.setAttribute('tabindex', node === tabStop ? '0' : '-1');
            circle.setAttribute('r', '6');
            circle.setAttribute('fill', accentColor);
            circle.setAttribute('fill-opacity', getNodeOpacity(node.degree));
            circle.setAttribute('stroke', '#fff');
            circle.setAttribute('stroke-width', '2');
            circle.style.cursor = 'pointer';

            // Mark current page node
            if (node.id === currentSlug) {
              circle.classList.add('lp-graph-node--current');
              circle.setAttribute('aria-current', 'page');
            }

            circle.addEventListener('mouseenter', function() {
              if (!selectedNode) highlightConnections(node);
            });
            circle.addEventListener('mouseleave', function() {
              if (!selectedNode) highlightConnections(focusedNode);
            });
            circle.addEventListener('focus', function() {
              focusedNode = node;
              setTabStop(node);
              if (selectedNode !== node) selectNode(null);
            });
            circle.addEventListener('blur', function() {
              focusedNode = null;
              if (!selectedNode) highlightConnections(null);
            });
            circle.addEventListener('click', function() { activateNode(node); });
            circle.addEventListener('keydown', function(event) {
              if (event.altKey || event.ctrlKey || event.metaKey) return;
              var next;
              switch (event.key) {
                case 'ArrowRight': case 'ArrowDown': next = (index + 1) % nodes.length; break;
                case 'ArrowLeft': case 'ArrowUp': next = (index + nodes.length - 1) % nodes.length; break;
                case 'Home': next = 0; break;
                case 'End': next = nodes.length - 1; break;
                case 'Enter': case ' ':
                  event.preventDefault();
                  if (!event.repeat) activateNode(node);
                  return;
                default: return;
              }
              event.preventDefault();
              nodes[next].element.focus();
            });

            nodeGroup.appendChild(circle);
            node.element = circle;

            var text = document.createElementNS('http://www.w3.org/2000/svg', 'text');
            text.setAttribute('class', 'lp-graph-label');
            text.setAttribute('text-anchor', 'middle');
            text.setAttribute('font-size', '0.5em');
            text.setAttribute('pointer-events', 'none');
            text.style.opacity = '0';
            text.style.fill = getComputedStyle(document.documentElement).getPropertyValue('--lp-text').trim();

            // Split long titles into multiple lines
            var title = node.title || 'Home';
            var maxChars = 18;
            var lines = [];

            if (title.length <= maxChars) {
              lines.push(title);
            } else {
              // Split into words and create lines
              var words = title.split(/[\s-]+/);
              var currentLine = '';

              words.forEach(function(word) {
                if ((currentLine + ' ' + word).trim().length <= maxChars) {
                  currentLine = (currentLine + ' ' + word).trim();
                } else {
                  if (currentLine) lines.push(currentLine);
                  currentLine = word;
                }
              });
              if (currentLine) lines.push(currentLine);

              // Limit to 2 lines max
              if (lines.length > 2) {
                lines = [lines[0], lines[1].substring(0, maxChars - 3) + '...'];
              }
            }

            // Store lines for positioning after simulation
            node.labelLines = lines;

            labelGroup.appendChild(text);
            node.label = text;
          });

          // Click on empty space clears selection
          svg.addEventListener('click', function(e) {
            if (e.target === svg) selectNode(null);
          });

          function highlightConnections(selected) {
            nodes.forEach(function(node) {
              var primary = selected ? node === selected : node.id === currentSlug;
              var neighbor = selected && selected.neighborIds.has(node.id);
              node.element.style.opacity = !selected || primary || neighbor ? '1' : '0.15';
              node.element.setAttribute('r', primary ? '8' : neighbor ? '7' : '6');
              node.label.style.opacity = primary ? '1' : neighbor ? '0.9' : '0';
            });
            linkGroup.classList.toggle('lp-graph-links--dimmed', !!selected);
            links.forEach(function(link) {
              link.element.classList.toggle('lp-graph-link--active',
                link.source === selected || link.target === selected);
            });
          }

          highlightConnections(null);

          // Pass 2: frame-budgeted physics with spatially indexed repulsion.
          // Link and tag attraction are linear in graph size; node repulsion
          // only checks nearby grid cells instead of every pair on every tick.
          function simulate() {
            var n = nodes.length;
            if (n === 0) return;

            var area = width * height;
            var idealSpacing = Math.sqrt(area / n);

            // Link distance: longer for better spread
            var linkRestLength = Math.max(120, Math.min(280, idealSpacing * 0.75));
            var collisionRadius = 25;
            var repulsionStrength = idealSpacing * idealSpacing * 1.2;
            var centerForce = 0.006;
            var iterations = Math.min(240, 80 + n * 2);
            if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
              iterations = Math.min(iterations, 80);
            }
            var padding = 35;
            var alpha = 0.3;
            var alphaDecay = Math.pow(0.01, 1 / iterations);
            var iteration = 0;
            var cellSize = Math.max(collisionRadius * 2, idealSpacing * 1.5);
            var repulsionRange = cellSize * 2;

            function applyPairForce(a, b) {
              var dx = b.x - a.x;
              var dy = b.y - a.y;
              var distSquared = dx * dx + dy * dy;
              if (distSquared > repulsionRange * repulsionRange) return;
              if (distSquared < 1) {
                dx = (Math.random() - 0.5) * 2;
                dy = (Math.random() - 0.5) * 2;
                distSquared = 1;
              }
              var dist = Math.sqrt(distSquared);
              var related = areConnected(a, b) || sharedTagCount(a, b) > 0 || shareNeighbors(a, b);
              var force = -repulsionStrength * (related ? 0.2 : 1) / distSquared;
              if (dist < collisionRadius * 2) {
                force -= (collisionRadius * 2 - dist) * 3;
              }
              var fx = (force * dx) / dist;
              var fy = (force * dy) / dist;
              a.vx += fx;
              a.vy += fy;
              b.vx -= fx;
              b.vy -= fy;
            }

            function tick() {
              nodes.forEach(function(node) { node.vx = 0; node.vy = 0; });

              // Spatial hash: typical work is proportional to nearby nodes,
              // while dense cells retain exact pairwise collision handling.
              var grid = new Map();
              nodes.forEach(function(node, index) {
                var gx = Math.floor(node.x / cellSize);
                var gy = Math.floor(node.y / cellSize);
                var key = gx + ',' + gy;
                if (!grid.has(key)) grid.set(key, []);
                grid.get(key).push(index);
              });
              nodes.forEach(function(a, i) {
                var gx = Math.floor(a.x / cellSize);
                var gy = Math.floor(a.y / cellSize);
                for (var ox = -2; ox <= 2; ox++) {
                  for (var oy = -2; oy <= 2; oy++) {
                    var nearby = grid.get((gx + ox) + ',' + (gy + oy));
                    if (!nearby) continue;
                    for (var p = 0; p < nearby.length; p++) {
                      var j = nearby[p];
                      if (j > i) applyPairForce(a, nodes[j]);
                    }
                  }
                }
              });

              // Exact spring forces only traverse real graph edges.
              links.forEach(function(link) {
                var a = link.source;
                var b = link.target;
                var dx = b.x - a.x;
                var dy = b.y - a.y;
                var dist = Math.max(1, Math.sqrt(dx * dx + dy * dy));
                var centralityMult = 1 + (getCentrality(a) + getCentrality(b)) * 0.5;
                var force = (dist - linkRestLength) * 0.1 * centralityMult;
                var fx = (force * dx) / dist;
                var fy = (force * dy) / dist;
                a.vx += fx;
                a.vy += fy;
                b.vx -= fx;
                b.vy -= fy;
              });

              // Pull tagged nodes toward their group centroid in O(nodes).
              attractionTagGroups.forEach(function(groupNodes) {
                if (!groupNodes || groupNodes.length < 2) return;
                var sumX = 0;
                var sumY = 0;
                groupNodes.forEach(function(node) {
                  sumX += node.x;
                  sumY += node.y;
                });
                var groupX = sumX / groupNodes.length;
                var groupY = sumY / groupNodes.length;
                groupNodes.forEach(function(node) {
                  node.vx += (groupX - node.x) * 0.025;
                  node.vy += (groupY - node.y) * 0.025;
                });
              });

              var cx = width / 2;
              var cy = height / 2;
              nodes.forEach(function(node) {
                var dx = cx - node.x;
                var dy = cy - node.y;
                node.vx += dx * centerForce;
                node.vy += dy * centerForce;
              });

              nodes.forEach(function(node) {
                node.vx *= 0.85;
                node.vy *= 0.85;
                node.x += node.vx * alpha;
                node.y += node.vy * alpha;
                node.x = Math.max(padding, Math.min(width - padding, node.x));
                node.y = Math.max(padding, Math.min(height - padding, node.y));
              });
              alpha *= alphaDecay;
              iteration++;
            }

            function draw() {
              var layoutCenterY = height / 2;
              nodes.forEach(function(node) {
                node.element.setAttribute('cx', node.x);
                node.element.setAttribute('cy', node.y);
                if (node.label && node.labelLines) {
                  if (!node.labelSpans) {
                    node.labelSpans = [];
                    node.labelLines.forEach(function(line) {
                      var tspan = document.createElementNS('http://www.w3.org/2000/svg', 'tspan');
                      tspan.textContent = line;
                      node.label.appendChild(tspan);
                      node.labelSpans.push(tspan);
                    });
                  }
                  var labelBelow = node.y < layoutCenterY;
                  var lineHeight = 12;
                  var offset = labelBelow ? 16 : -(8 + (node.labelLines.length - 1) * lineHeight);
                  node.label.setAttribute('x', node.x);
                  node.label.setAttribute('y', node.y);
                  node.labelSpans.forEach(function(tspan, idx) {
                    tspan.setAttribute('x', node.x);
                    tspan.setAttribute('dy', idx === 0 ? offset : lineHeight);
                  });
                }
              });
              links.forEach(function(link) {
                link.element.setAttribute('x1', link.source.x);
                link.element.setAttribute('y1', link.source.y);
                link.element.setAttribute('x2', link.target.x);
                link.element.setAttribute('y2', link.target.y);
              });
            }

            function runFrame() {
              var started = performance.now();
              do {
                tick();
              } while (iteration < iterations && alpha >= 0.005 && performance.now() - started < 10);
              draw();
              if (iteration < iterations && alpha >= 0.005) {
                requestAnimationFrame(runFrame);
                return;
              }
            }

            draw();
            requestAnimationFrame(runFrame);
          }

          simulate();
        }
      })();
      {{end}}
      {{if .Site.Search}}
      // Search functionality
      (function() {
        var overlay = document.getElementById('lp-search-overlay');
        var input = document.getElementById('lp-search-input');
        var results = document.getElementById('lp-search-results');
        var toggleBtn = document.querySelector('.lp-search-toggle');
        var backdrop = overlay.querySelector('.lp-search-backdrop');
        var searchIndex = null;
        var loadingIndex = false;
        var selectedIndex = -1;

        function openSearch(trigger) {
          if (!openDialog(overlay, 'lp-search-overlay--open', input, trigger)) return;
          input.value = '';
          results.textContent = '';
          selectedIndex = -1;

          if (!searchIndex && !loadingIndex) {
            loadingIndex = true;
            fetch(LP_BASE_PATH + '/search-index.json')
              .then(function(r) {
                if (!r.ok) throw new Error('Search index unavailable');
                return r.json();
              })
              .then(function(data) {
                searchIndex = data || [];
                // The reader may have typed or reopened search during the fetch.
                if (overlay.classList.contains('lp-search-overlay--open')) search(input.value);
              })
              .catch(function() {
                if (overlay.classList.contains('lp-search-overlay--open')) {
                  results.textContent = 'Search is unavailable. Reopen search to retry.';
                }
              })
              .finally(function() { loadingIndex = false; });
          }
        }

        function search(query) {
          // Preserve the retry message after a failed load.
          if (!searchIndex && !loadingIndex) return;
          if (!searchIndex || !query.trim()) {
            results.textContent = '';
            selectedIndex = -1;
            return;
          }

          var q = query.toLowerCase();
          var scored = [];
          searchIndex.forEach(function(item) {
            var titleLower = item.title.toLowerCase();
            var contentLower = item.content.toLowerCase();
            var score = 0;

            // Title matches (highest priority)
            if (titleLower === q) {
              score = 100; // Exact title match
            } else if (titleLower.indexOf(q) === 0) {
              score = 80; // Title starts with query
            } else if (titleLower.indexOf(q) !== -1) {
              score = 60; // Title contains query
            }

            // Tag matches
            if (item.tags && item.tags.some(function(t) { return t.toLowerCase().indexOf(q) !== -1; })) {
              score = Math.max(score, 40);
            }

            // Content matches (lowest priority)
            if (contentLower.indexOf(q) !== -1) {
              score = Math.max(score, 20);
            }

            if (score > 0) {
              scored.push({ item: item, score: score });
            }
          });

          // Sort by score descending
          scored.sort(function(a, b) { return b.score - a.score; });
          var matches = scored.slice(0, 10).map(function(s) { return s.item; });

          if (matches.length === 0) {
            results.textContent = '';
            var empty = document.createElement('div');
            empty.className = 'lp-search-empty';
            empty.textContent = 'No results found';
            results.appendChild(empty);
            selectedIndex = -1;
            return;
          }

          results.textContent = '';
          matches.forEach(function(item, i) {
            var snippet = getSnippet(item.content, q);
            var link = document.createElement('a');
            link.className = 'lp-search-result';
            link.setAttribute('href', item.url);
            link.dataset.index = String(i);

            var title = document.createElement('span');
            title.className = 'lp-search-result-title';
            appendHighlightedText(title, item.title, q);
            link.appendChild(title);

            if (snippet) {
              var snippetEl = document.createElement('span');
              snippetEl.className = 'lp-search-result-snippet';
              appendHighlightedText(snippetEl, snippet, q);
              link.appendChild(snippetEl);
            }

            results.appendChild(link);
          });
          selectedIndex = -1;
        }

        function getSnippet(content, query) {
          var idx = content.toLowerCase().indexOf(query);
          if (idx === -1) return '';
          var start = Math.max(0, idx - 40);
          var end = Math.min(content.length, idx + query.length + 60);
          var snippet = content.substring(start, end);
          if (start > 0) snippet = '...' + snippet;
          if (end < content.length) snippet = snippet + '...';
          return snippet;
        }

        function appendHighlightedText(parent, text, query) {
          text = String(text || '');
          var lowerText = text.toLowerCase();
          var lowerQuery = query.toLowerCase();
          var offset = 0;
          var match;

          while ((match = lowerText.indexOf(lowerQuery, offset)) !== -1) {
            parent.appendChild(document.createTextNode(text.substring(offset, match)));
            var mark = document.createElement('mark');
            mark.textContent = text.substring(match, match + query.length);
            parent.appendChild(mark);
            offset = match + query.length;
          }
          parent.appendChild(document.createTextNode(text.substring(offset)));
        }

        function updateSelection() {
          var items = results.querySelectorAll('.lp-search-result');
          items.forEach(function(item, i) {
            item.classList.toggle('lp-search-result--selected', i === selectedIndex);
          });
          if (selectedIndex >= 0 && items[selectedIndex]) {
            items[selectedIndex].scrollIntoView({ block: 'nearest' });
          }
        }

        var closeBtn = overlay.querySelector('.lp-search-close');

        toggleBtn.addEventListener('click', function() { openSearch(toggleBtn); });
        backdrop.addEventListener('click', closeDialog);
        closeBtn.addEventListener('click', closeDialog);

        input.addEventListener('input', function() {
          search(input.value);
        });

        input.addEventListener('keydown', function(e) {
          var items = results.querySelectorAll('.lp-search-result');
          if (e.key === 'ArrowDown') {
            e.preventDefault();
            selectedIndex = Math.min(selectedIndex + 1, items.length - 1);
            updateSelection();
          } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            selectedIndex = Math.max(selectedIndex - 1, -1);
            updateSelection();
          } else if (e.key === 'Enter' && selectedIndex >= 0 && items[selectedIndex]) {
            e.preventDefault();
            window.location.href = items[selectedIndex].getAttribute('href');
          }
        });

        document.addEventListener('keydown', function(e) {
          if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
            e.preventDefault();
            if (activeDialog && activeDialog.overlay === overlay) {
              closeDialog();
            } else if (!activeDialog) {
              var trigger = document.activeElement;
              openSearch(trigger && trigger !== document.body ? trigger : toggleBtn);
            }
          }
        });
      })();
      {{end}}

      // Link preview on hover. Uses search-index.json (always emitted) so
      // previews keep working when the search UI is disabled.
      (function() {
        var previewEl = null;
        var previewIndex = null;
        var hideTimeout = null;
        var currentLink = null;

        function createPreview() {
          if (previewEl) return;
          previewEl = document.createElement('div');
          previewEl.className = 'lp-link-preview';
          previewEl.innerHTML = '<div class="lp-link-preview-title"></div><div class="lp-link-preview-content"></div>';
          document.body.appendChild(previewEl);

          previewEl.addEventListener('mouseenter', function() {
            clearTimeout(hideTimeout);
          });
          previewEl.addEventListener('mouseleave', function() {
            hidePreview();
          });
        }

        function showPreview(link, item) {
          createPreview();
          clearTimeout(hideTimeout);
          currentLink = link;

          var title = previewEl.querySelector('.lp-link-preview-title');
          var content = previewEl.querySelector('.lp-link-preview-content');
          title.textContent = item.title;
          content.textContent = item.content.substring(0, 200) + (item.content.length > 200 ? '...' : '');

          var rect = link.getBoundingClientRect();
          var scrollTop = window.pageYOffset || document.documentElement.scrollTop;
          var scrollLeft = window.pageXOffset || document.documentElement.scrollLeft;

          previewEl.style.display = 'block';
          previewEl.style.opacity = '0';

          // Position below link by default
          var top = rect.bottom + scrollTop + 8;
          var left = rect.left + scrollLeft;

          // Check if preview would go off-screen bottom
          var previewHeight = previewEl.offsetHeight;
          if (rect.bottom + previewHeight + 20 > window.innerHeight) {
            top = rect.top + scrollTop - previewHeight - 8;
          }

          // Check if preview would go off-screen right
          var previewWidth = previewEl.offsetWidth;
          if (left + previewWidth > window.innerWidth - 20) {
            left = window.innerWidth - previewWidth - 20;
          }

          previewEl.style.top = top + 'px';
          previewEl.style.left = left + 'px';
          previewEl.style.opacity = '1';
        }

        function hidePreview() {
          hideTimeout = setTimeout(function() {
            if (previewEl) {
              previewEl.style.display = 'none';
            }
            currentLink = null;
          }, 100);
        }

        function loadPreviewIndex(callback) {
          if (previewIndex) {
            callback(previewIndex);
            return;
          }
          fetch(LP_BASE_PATH + '/search-index.json')
            .then(function(r) { return r.json(); })
            .then(function(data) {
              previewIndex = {};
              data.forEach(function(item) {
                previewIndex[item.url] = item;
              });
              callback(previewIndex);
            })
            .catch(function() {
              previewIndex = {};
              callback(previewIndex);
            });
        }

        // Only the linked section homes have inline preview data. They
        // remain outside the search results, including in index-only sites.
        var sections = Object.create(null);
        document.querySelectorAll('template[data-lp-section-url]').forEach(function(item) {
          sections[item.dataset.lpSectionUrl] = { title: item.dataset.title, content: item.dataset.description };
        });

        // Attach to all wikilinks and backlinks
        document.querySelectorAll('.lp-wikilink, .lp-backlink').forEach(function(link) {
          var url = (link.getAttribute('href') || '').split('#')[0];
          if (!url) return;

          link.addEventListener('mouseenter', function() {
            if (sections[url]) {
              showPreview(link, sections[url]);
              return;
            }
            loadPreviewIndex(function(index) {
              var item = index[url];
              if (item) {
                showPreview(link, item);
              }
            });
          });

          link.addEventListener('mouseleave', function() {
            hidePreview();
          });
        });
      })();
    });

  {{end}}
  {{define "clientScriptMermaid"}}(function() {
    var diagrams = document.querySelectorAll('.mermaid');
    if (!diagrams.length) return;

    // Diagram colors come from the --lp-diagram-* custom properties that
    // every theme preset declares, so diagrams follow the preset and the
    // reader's light/dark choice instead of mermaid's stock palette. The
    // properties are resolved through a probe element because
    // getComputedStyle leaves color-mix() inside a custom property
    // unevaluated, and the result is normalized to rgb()/rgba() because
    // mermaid's color parser does not read the color(srgb ...) form browsers
    // use for mixed colors.
    function normalizeColor(value) {
      if (/^rgba?\(/.test(value)) return value;
      var m = /^color\(srgb\s+([-\d.]+)\s+([-\d.]+)\s+([-\d.]+)(?:\s*\/\s*([\d.]+%?))?\)$/.exec(value);
      if (!m) return '';
      var channel = function(v) { return Math.max(0, Math.min(255, Math.round(parseFloat(v) * 255))); };
      var alpha = m[4] === undefined ? 1
        : m[4].slice(-1) === '%' ? parseFloat(m[4]) / 100 : parseFloat(m[4]);
      return 'rgba(' + channel(m[1]) + ', ' + channel(m[2]) + ', ' + channel(m[3]) + ', ' + alpha + ')';
    }

    function probe(property, name) {
      var el = document.createElement('span');
      el.style[property] = 'var(' + name + ')';
      diagrams[0].appendChild(el);
      var value = getComputedStyle(el)[property];
      diagrams[0].removeChild(el);
      return value;
    }

    function themeVariables() {
      var vars = {
        darkMode: document.documentElement.getAttribute('data-theme') === 'dark',
        fontFamily: probe('fontFamily', '--lp-diagram-font'),
        fontSize: '15px'
      };
      var colors = {
        background: '--lp-diagram-surface',
        edgeLabelBackground: '--lp-diagram-surface',
        primaryColor: '--lp-diagram-primary',
        primaryBorderColor: '--lp-diagram-primary-border',
        primaryTextColor: '--lp-diagram-text',
        secondaryColor: '--lp-diagram-secondary',
        secondaryTextColor: '--lp-diagram-text',
        tertiaryColor: '--lp-diagram-tertiary',
        tertiaryTextColor: '--lp-diagram-text',
        noteBkgColor: '--lp-diagram-secondary',
        noteBorderColor: '--lp-diagram-primary-border',
        noteTextColor: '--lp-diagram-text',
        lineColor: '--lp-diagram-line',
        textColor: '--lp-diagram-text',
        titleColor: '--lp-diagram-text'
      };
      Object.keys(colors).forEach(function(key) {
        var color = normalizeColor(probe('color', colors[key]));
        if (color) vars[key] = color;
      });
      return vars;
    }

    // mermaid replaces each diagram's source with an SVG, so the source is
    // kept here to render again when the reader switches theme.
    var sources = [];
    for (var i = 0; i < diagrams.length; i++) sources.push(diagrams[i].innerHTML);

    function render() {
      if (!window.mermaid) return;
      for (var i = 0; i < diagrams.length; i++) {
        if (diagrams[i].hasAttribute('data-processed')) {
          diagrams[i].removeAttribute('data-processed');
          diagrams[i].innerHTML = sources[i];
        }
      }
      // securityLevel and htmlLabels are the hardening. Without 'secure',
      // a diagram could undo both from its own source with an init
      // directive -- %%{init: {'flowchart': {'htmlLabels': true}}}%% --
      // because mermaid only refuses to apply directive keys listed here.
      // The list is enforced at top-level key granularity, so the whole
      // flowchart/sequence subtree has to be locked to pin the label flags
      // inside them. Diagram-level overrides of those sections are the
      // deliberate cost.
      //
      // Locking htmlLabels off also disables math: mermaid renders KaTeX
      // through the HTML-label path only, so $$...$$ stays literal text
      // rather than reaching the bundled KaTeX parser.
      //
      // theme and themeVariables stay unlocked on purpose: they are
      // cosmetic, and an author may still pick another look per diagram.
      mermaid.initialize({
        startOnLoad: false,
        securityLevel: 'strict',
        theme: 'base',
        themeVariables: themeVariables(),
        htmlLabels: false,
        flowchart: { htmlLabels: false, useHtmlLabels: false },
        sequence: { useHtmlLabels: false },
        legacyMathML: false,
        forceLegacyMathML: false,
        secure: [
          'secure', 'securityLevel', 'startOnLoad', 'maxTextSize',
          'suppressErrorRendering', 'maxEdges', 'htmlLabels',
          'flowchart', 'sequence', 'legacyMathML', 'forceLegacyMathML'
        ]
      });
      mermaid.run({ nodes: diagrams });
    }

    document.addEventListener('lp:themechange', render);

    var s = document.createElement('script');
    s.src = LP_BASE_PATH + '/static/leafpress/mermaid/mermaid.min.js';
    s.onload = render;
    document.body.appendChild(s);
  })();
  {{end}}
</body>
</html>
{{define "pageReferences"}}
    {{range .Page.SectionPreviews}}
    <template data-lp-section-url="{{$.Site.BasePath}}{{.Permalink}}" data-title="{{.Title}}" data-description="{{.Description}}"></template>
    {{end}}
    {{if .Page.Backlinks}}
    <aside class="lp-backlinks">
      <h2 class="lp-backlinks-title">Referenced from</h2>
      <ul class="lp-backlinks-list">
        {{range .Page.Backlinks}}
        <li><a class="lp-backlink" href="{{$.Site.BasePath}}{{.Permalink}}">{{.Title}}</a></li>
        {{end}}
      </ul>
    </aside>
    {{end}}
{{end}}`

const pageTemplate = `
{{define "title"}}{{if eq .Page.Slug ""}}{{.Site.Title}}{{else}}{{.Page.Title}} | {{.Site.Title}}{{end}}{{end}}
{{define "currentSlug"}}{{.Page.Slug}}{{end}}
{{define "seo"}}
  <meta name="description" content="{{.Page.SEODescription}}">
  {{if .Site.BaseURL}}<link rel="canonical" href="{{.Site.BaseURL}}{{.Page.Permalink}}">{{end}}
  <meta property="og:title" content="{{.Page.Title}}">
  <meta property="og:description" content="{{.Page.SEODescription}}">
  <meta property="og:type" content="article">
  <meta property="og:site_name" content="{{.Site.Title}}">
  {{if .Site.BaseURL}}<meta property="og:url" content="{{.Site.BaseURL}}{{.Page.Permalink}}">{{end}}
  {{if .Page.Image}}<meta property="og:image" content="{{pageImageURL .Site.BaseURL .Page.Image}}">
  <meta name="twitter:image" content="{{pageImageURL .Site.BaseURL .Page.Image}}">
  {{else if .Site.Image}}<meta property="og:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">
  <meta name="twitter:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">{{end}}
  <meta name="twitter:card" content="{{if or .Page.Image .Site.Image}}summary_large_image{{else}}summary{{end}}">
  <meta name="twitter:title" content="{{.Page.Title}}">
  <meta name="twitter:description" content="{{.Page.SEODescription}}">
{{end}}
{{define "content"}}
<div class="lp-page-container">
  {{if .TOC}}
  <aside class="lp-toc">
    <nav class="lp-toc-nav">
      <ul class="lp-toc-list">
        {{range .TOC}}
        <li class="lp-toc-item lp-toc-level-{{.Level}}">
          <a href="#{{.ID}}" class="lp-toc-link">{{.Text}}</a>
        </li>
        {{end}}
      </ul>
    </nav>
  </aside>
  {{end}}

  <article class="lp-article">
    <header class="lp-header">
      <h1 class="lp-title">{{.Page.Title}}</h1>
      <div class="lp-header-details">
        <div class="lp-meta">
          {{if .Page.Growth}}
          <span class="lp-growth lp-growth--{{.Page.Growth}}" data-growth="{{.Page.Growth}}" role="img" tabindex="0" aria-label="{{growthDescription .Page.Growth}}">{{growthEmoji .Page.Growth}}</span>
          {{end}}
          {{if .Page.ReadingTime}}
          <span class="lp-reading-time">{{.Page.ReadingTimeDisplay}}</span>
          {{end}}
          {{if and .Page.HasModified (not .Page.Date.IsZero)}}
          <span class="lp-date-info">Updated <time class="lp-modified" datetime="{{.Page.ISOModified}}">{{.Page.FormattedModified}}</time> · Created <time class="lp-date" datetime="{{.Page.ISODate}}">{{.Page.FormattedDate}}</time></span>
          {{else if .Page.HasModified}}
          <span class="lp-date-info">Updated <time class="lp-modified" datetime="{{.Page.ISOModified}}">{{.Page.FormattedModified}}</time></span>
          {{else if not .Page.Date.IsZero}}
          <span class="lp-date-info">Created <time class="lp-date" datetime="{{.Page.ISODate}}">{{.Page.FormattedDate}}</time></span>
          {{end}}
        </div>
        {{if .Site.Sharing}}<div class="lp-share-actions" role="group" aria-label="Page sharing">
          <button type="button" class="lp-share-button lp-share-native" aria-label="Share this page" title="Share this page" hidden>
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <circle cx="18" cy="5" r="3"></circle>
              <circle cx="6" cy="12" r="3"></circle>
              <circle cx="18" cy="19" r="3"></circle>
              <path d="m8.6 10.5 6.8-4M8.6 13.5l6.8 4"></path>
            </svg>
          </button>
          <button type="button" class="lp-share-button lp-share-copy-button" aria-label="Copy link" title="Copy link">
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <rect x="9" y="9" width="13" height="13" rx="2"></rect>
              <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path>
            </svg>
          </button>
          <span class="lp-share-status" role="status" aria-live="polite"></span>
        </div>{{end}}
      </div>
      {{if .Page.Tags}}
      <div class="lp-tags">
        {{range .Page.Tags}}
        <a class="lp-tag" href="{{$.Site.BasePath}}/tags/{{. | tagKey}}/">#{{.}}</a>
        {{end}}
      </div>
      {{end}}
    </header>

    <div class="lp-content">
      {{.Content}}
    </div>

    {{template "pageReferences" .}}
  </article>
</div>
{{end}}
{{define "pageOverlays"}}
{{end}}
`

const indexTemplate = `
{{define "title"}}{{.Title}} | {{.Site.Title}}{{end}}
{{define "currentSlug"}}{{with .Page}}{{.Slug}}{{end}}{{end}}
{{define "feeds"}}{{if .HasSectionFeed}}<link rel="alternate" type="application/rss+xml" title="{{.Title}} | {{.Site.Title}}" href="{{.Site.BasePath}}{{.CurrentPath}}feed.xml">{{end}}{{end}}
{{define "seo"}}
  <meta name="description" content="{{if and .Site.Description (eq .CurrentPath "/")}}{{.Site.Description}}{{else}}{{.Title}} - {{.Site.Title}}{{end}}">
  {{if .Site.BaseURL}}<link rel="canonical" href="{{.Site.BaseURL}}{{.CurrentPath}}">{{end}}
  <meta property="og:title" content="{{.Title}}">
  <meta property="og:description" content="{{if and .Site.Description (eq .CurrentPath "/")}}{{.Site.Description}}{{else}}{{.Title}} - {{.Site.Title}}{{end}}">
  <meta property="og:type" content="website">
  <meta property="og:site_name" content="{{.Site.Title}}">
  {{if .Site.BaseURL}}<meta property="og:url" content="{{.Site.BaseURL}}{{.CurrentPath}}">{{end}}
  {{if .Site.Image}}<meta property="og:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">
  <meta name="twitter:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">{{end}}
  <meta name="twitter:card" content="{{if .Site.Image}}summary_large_image{{else}}summary{{end}}">
  <meta name="twitter:title" content="{{.Title}}">
  <meta name="twitter:description" content="{{if and .Site.Description (eq .CurrentPath "/")}}{{.Site.Description}}{{else}}{{.Title}} - {{.Site.Title}}{{end}}">
{{end}}
{{define "content"}}
<div class="lp-section">
  <h1 class="lp-section-title">{{.Title}}</h1>
  {{if .ShowList}}<p class="lp-section-count">{{len .Pages}} items in {{.Title}}</p>{{end}}

  {{if .Intro}}
  <div class="lp-section-intro lp-content">
    {{.Intro}}
  </div>
  {{end}}

  {{if .ShowList}}
  <ul class="lp-index lp-index--columns-{{.Site.Theme.ResolvedListColumns}}">
    {{range .Pages}}
    <li class="lp-index-item">
      <a class="lp-index-link" href="{{$.Site.BasePath}}{{.Permalink}}">
        {{if .Growth}}
        <span class="lp-index-growth lp-index-growth--{{.Growth}}" role="img" aria-label="{{growthDescription .Growth}}">{{growthEmoji .Growth}}</span>
        {{end}}
        <span class="lp-index-title">{{.Title}}</span>
      </a>
      {{if .DisplayDate}}
      <time class="lp-index-date" datetime="{{.DisplayDateISO}}">{{.DisplayDate}}</time>
      {{end}}
    </li>
    {{end}}
  </ul>
  {{end}}
  {{if .Page}}{{template "pageReferences" .}}{{end}}
</div>
{{end}}
`

const tagIndexTemplate = `
{{define "title"}}Tags | {{.Site.Title}}{{end}}
{{define "currentSlug"}}tags{{end}}
{{define "seo"}}
  <meta name="description" content="Browse all tags - {{.Site.Title}}">
  {{if .Site.BaseURL}}<link rel="canonical" href="{{.Site.BaseURL}}/tags/">{{end}}
  <meta property="og:title" content="Tags">
  <meta property="og:description" content="Browse all tags - {{.Site.Title}}">
  <meta property="og:type" content="website">
  <meta property="og:site_name" content="{{.Site.Title}}">
  {{if .Site.BaseURL}}<meta property="og:url" content="{{.Site.BaseURL}}/tags/">{{end}}{{if .Site.Image}}
  <meta property="og:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">
  <meta name="twitter:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">{{end}}
  <meta name="twitter:card" content="{{if .Site.Image}}summary_large_image{{else}}summary{{end}}">
  <meta name="twitter:title" content="Tags">
  <meta name="twitter:description" content="Browse all tags - {{.Site.Title}}">
{{end}}
{{define "content"}}
<div class="lp-section">
  <h1 class="lp-section-title">Tags</h1>

  <div class="lp-tag-cloud">
    {{range .Tags}}
    <a class="lp-tag-cloud-item" href="{{$.Site.BasePath}}/tags/{{.Name | tagKey}}/">
      #{{.Name}} <span class="lp-tag-count">({{.Count}})</span>
    </a>
    {{end}}
  </div>
</div>
{{end}}
`

const tagPageTemplate = `
{{define "title"}}#{{.Tag}} | {{.Site.Title}}{{end}}
{{define "currentSlug"}}tags/{{.Tag}}{{end}}
{{define "feeds"}}{{if .Site.RSS}}<link rel="alternate" type="application/rss+xml" title="#{{.Tag}} | {{.Site.Title}}" href="{{.Site.BasePath}}/tags/{{.Tag}}/feed.xml">{{end}}{{end}}
{{define "seo"}}
  <meta name="description" content="Pages tagged with #{{.Tag}} - {{.Site.Title}}">
  {{if .Site.BaseURL}}<link rel="canonical" href="{{.Site.BaseURL}}/tags/{{.Tag}}/">{{end}}
  <meta property="og:title" content="#{{.Tag}}">
  <meta property="og:description" content="Pages tagged with #{{.Tag}} - {{.Site.Title}}">
  <meta property="og:type" content="website">
  <meta property="og:site_name" content="{{.Site.Title}}">
  {{if .Site.BaseURL}}<meta property="og:url" content="{{.Site.BaseURL}}/tags/{{.Tag}}/">{{end}}{{if .Site.Image}}
  <meta property="og:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">
  <meta name="twitter:image" content="{{if .Site.BaseURL}}{{.Site.BaseURL}}{{end}}{{.Site.Image}}">{{end}}
  <meta name="twitter:card" content="{{if .Site.Image}}summary_large_image{{else}}summary{{end}}">
  <meta name="twitter:title" content="#{{.Tag}}">
  <meta name="twitter:description" content="Pages tagged with #{{.Tag}} - {{.Site.Title}}">
{{end}}
{{define "content"}}
<div class="lp-section">
  <h1 class="lp-section-title">#{{.Tag}}</h1>

  <ul class="lp-index lp-index--columns-{{.Site.Theme.ResolvedListColumns}}">
    {{range .Pages}}
    <li class="lp-index-item">
      <a class="lp-index-link" href="{{$.Site.BasePath}}{{.Permalink}}">
        {{if .Growth}}
        <span class="lp-index-growth lp-index-growth--{{.Growth}}" role="img" aria-label="{{growthDescription .Growth}}">{{growthEmoji .Growth}}</span>
        {{end}}
        <span class="lp-index-title">{{.Title}}</span>
      </a>
      {{if .DisplayDate}}
      <time class="lp-index-date" datetime="{{.DisplayDateISO}}">{{.DisplayDate}}</time>
      {{end}}
    </li>
    {{end}}
  </ul>
</div>
{{end}}
`

const notFoundTemplate = `
{{define "title"}}Page Not Found | {{.Site.Title}}{{end}}
{{define "currentSlug"}}{{end}}
{{define "seo"}}
  <meta name="robots" content="noindex">
{{end}}
{{define "content"}}
<div class="lp-not-found">
  <h1 class="lp-not-found-title">404</h1>
  <p class="lp-not-found-message">This page doesn't exist yet.</p>
  <a class="lp-not-found-link" href="{{.Site.BasePath}}/">Return home</a>
</div>
{{end}}
`
