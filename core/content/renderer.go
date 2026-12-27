package content

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	gmtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	xhtml "golang.org/x/net/html"
)

// RendererOptions selects the Markdown dialect and path prefix shared by
// filesystem builds and the JSON renderer.
type RendererOptions struct {
	BasePath  string
	Wikilinks bool
	Subscript bool
}

// Renderer converts markdown to HTML
type Renderer struct {
	md               goldmark.Markdown
	mdEscaped        goldmark.Markdown // Lazily built variant that escapes raw HTML (see SetEscapeRawHTML)
	resolver         *LinkResolver
	options          RendererOptions
	plainBrokenLinks bool // Render unresolved wikilinks as plain text instead of a styled span
	escapeRawHTML    bool // Render raw HTML in markdown as visibly escaped text instead of passing it through
	wikiRenderer     *wikiLinkHTMLRenderer
}

// Buffer pool for markdown rendering (reduces allocations)
var bufferPool = sync.Pool{
	New: func() interface{} {
		return new(bytes.Buffer)
	},
}

// newGoldmark builds the goldmark instance shared by both render modes.
// The default mode uses html.WithUnsafe() (raw HTML passes through, as
// always). The escaping mode instead registers rawHTMLEscaper for the raw
// HTML node kinds — and, since WithUnsafe is dropped, goldmark also filters
// dangerous link/image URLs (javascript:, data:, ...) in that mode.
func (r *Renderer) newGoldmark(escapeRawHTML bool) goldmark.Markdown {
	scripts := scriptParser{subscript: r.options.Subscript}
	rendererOpts := []renderer.Option{
		html.WithHardWraps(),
		html.WithXHTML(),
		renderer.WithNodeRenderers(
			util.Prioritized(citationRenderer{}, 500),
			util.Prioritized(youTubeRenderer{}, 500),
			util.Prioritized(scripts, 500),
			util.Prioritized(markParser{}, 500),
		),
	}
	if escapeRawHTML {
		rendererOpts = append(rendererOpts,
			renderer.WithNodeRenderers(util.Prioritized(&rawHTMLEscaper{}, 100)))
	} else {
		rendererOpts = append(rendererOpts, html.WithUnsafe()) // Allow raw HTML in markdown
	}

	extensions := []goldmark.Extender{
		extension.GFM, // GitHub Flavored Markdown
		extension.Typographer,
		extension.NewFootnote(),
		newInlineTagExtension(r.options.BasePath),
		highlighting.NewHighlighting(
			highlighting.WithStyle("github"),
			highlighting.WithFormatOptions(
				chromahtml.WithClasses(true),
				chromahtml.WithLineNumbers(false),
			),
		),
	}
	if r.wikiRenderer != nil {
		extensions = append(extensions, &wikiLinkExtension{renderer: r.wikiRenderer})
	}

	return goldmark.New(
		goldmark.WithExtensions(extensions...),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithInlineParsers(util.Prioritized(scripts, 400), util.Prioritized(markParser{}, 400)),
		),
		goldmark.WithRendererOptions(rendererOpts...),
	)
}

// NewRenderer creates a new markdown renderer
func NewRenderer(resolver *LinkResolver, enableWikilinks bool, basePath string) *Renderer {
	return NewRendererWithOptions(resolver, RendererOptions{BasePath: basePath, Wikilinks: enableWikilinks})
}

// NewRendererWithOptions creates a renderer with the supplied site options.
func NewRendererWithOptions(resolver *LinkResolver, opts RendererOptions) *Renderer {
	r := &Renderer{resolver: resolver, options: opts}
	if opts.Wikilinks {
		r.wikiRenderer = &wikiLinkHTMLRenderer{resolver: resolver, basePath: opts.BasePath}
	}
	r.md = r.newGoldmark(false)
	return r
}

// SetPlainBrokenLinks controls how unresolved wikilinks are rendered.
// By default (false), a broken wikilink renders as a styled span
// (<span class="lp-broken-link">…</span>). When enabled, broken wikilinks
// render as plain display text instead — no anchor, no class.
func (r *Renderer) SetPlainBrokenLinks(plain bool) {
	r.plainBrokenLinks = plain
	if r.wikiRenderer != nil {
		r.wikiRenderer.plainBrokenLinks = plain
	}
}

// SetEscapeRawHTML controls how raw HTML in markdown is rendered.
// By default (false), raw HTML passes through unchanged (goldmark's unsafe
// mode) — appropriate for trusted single-author content. When enabled, raw
// HTML renders as visibly escaped text (e.g. <script> becomes &lt;script&gt;
// in the output, so the reader sees the literal characters the author
// typed), and renderer-generated HTML (wikilinks, callouts, media embeds)
// is still emitted live. Call this before Render; it is not safe to call
// concurrently with Render.
func (r *Renderer) SetEscapeRawHTML(escape bool) {
	r.escapeRawHTML = escape
	if escape && r.mdEscaped == nil {
		r.mdEscaped = r.newGoldmark(true)
	}
}

// Render converts markdown to HTML, processing wiki-links
func (r *Renderer) Render(content string) (string, []string) {
	return r.render(content, nil)
}

// RenderPage resolves same-page fragments without sharing mutable state
// between concurrent renders.
func (r *Renderer) RenderPage(page *Page) (string, []string) {
	return r.render(page.RawContent, page)
}

func (r *Renderer) render(content string, current *Page) (string, []string) {
	var warnings []string

	md := r.md
	if r.escapeRawHTML {
		md = r.mdEscaped
	}

	// In escape mode, renderer-generated HTML is swapped for placeholder
	// tokens so the raw-HTML escaper only sees author-typed HTML.
	var trusted *trustedChunks
	if r.escapeRawHTML {
		trusted = newTrustedChunks()
	}

	processed := r.processCallouts(md, content, trusted)

	// Get buffer from pool (reduces allocations)
	buf := bufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer bufferPool.Put(buf)

	// Render markdown to HTML
	source := []byte(processed)
	document := md.Parser().Parse(gmtext.NewReader(source))
	if strings.Contains(processed, "youtu") {
		markYouTubeEmbeds(document, source)
	}
	if strings.Contains(processed, ">") {
		markCitations(document, source)
	}
	if r.options.Wikilinks {
		warnings = append(warnings, resolveWikiLinks(document, r.resolver, current)...)
	}
	if err := md.Renderer().Render(buf, source, document); err != nil {
		warnings = append(warnings, "markdown conversion error: "+err.Error())
		if r.escapeRawHTML {
			return stdhtml.EscapeString(content), warnings
		}
		return content, warnings
	}

	rendered := buf.String()
	if trusted != nil {
		rendered = trusted.restore(rendered)
	}

	// Post-markdown processing (single pass)
	html := r.processPostMarkdown(rendered)

	return html, warnings
}

// Pre-compiled regexes (compiled once at startup)
var (
	obsidianImageRegex = regexp.MustCompile(`!\[\[([^\]|]+?)(?:\|([^\]]+))?\]\]`)
	externalLinkOpen   = regexp.MustCompile(`^<a (href="https?://[^"]+")( title="[^"]*")?>$`)
	// Mermaid code block detection (Chroma-highlighted or plain)
	mermaidRegex = regexp.MustCompile(`(?s)<pre[^>]*><code[^>]*class="[^"]*language-mermaid[^"]*"[^>]*>(.*?)</code></pre>|<div class="highlight"><pre[^>]*class="chroma"><code class="language-mermaid"[^>]*>(.*?)</code></pre></div>`)
	// Callout regex: matches > [!type] or > [!type] title followed by content lines
	calloutStartRegex = regexp.MustCompile(`(?m)^>[ \t]*\[!(\w+)\](?:[ \t]+(.*))?\r?$`)
	// Image regex for lazy loading (captures attributes, handles self-closing)
	imgTagFullRegex = regexp.MustCompile(`<img\s+([^>]*?)\s*/?\s*>`)
)

// calloutTypes maps callout type to display title and icon
var calloutTypes = map[string]struct {
	title string
	icon  string
}{
	"note":      {"Note", "📝"},
	"tip":       {"Tip", "💡"},
	"hint":      {"Hint", "💡"},
	"important": {"Important", "❗"},
	"warning":   {"Warning", "⚠️"},
	"caution":   {"Caution", "⚠️"},
	"danger":    {"Danger", "🔴"},
	"error":     {"Error", "🔴"},
	"info":      {"Info", "ℹ️"},
	"todo":      {"Todo", "☑️"},
	"example":   {"Example", "📋"},
	"quote":     {"Quote", "💬"},
	"question":  {"Question", "❓"},
	"faq":       {"FAQ", "❓"},
	"success":   {"Success", "✅"},
	"check":     {"Check", "✅"},
	"done":      {"Done", "✅"},
	"fail":      {"Fail", "❌"},
	"failure":   {"Failure", "❌"},
	"bug":       {"Bug", "🐛"},
	"abstract":  {"Abstract", "📄"},
	"summary":   {"Summary", "📄"},
	"tldr":      {"TL;DR", "📄"},
}

func (r *Renderer) processMedia(md goldmark.Markdown, content string, trusted *trustedChunks) string {
	if !strings.Contains(content, "![[") {
		return content
	}
	protected, restoreCode := protectMarkdownCode(md, content)
	return restoreCode.Replace(r.processObsidianImagesProtected(protected, trusted, restoreCode))
}

// Callout titles are rendered literally. Keep a blank quote line so a
// title cannot contribute links or tags, or join two Markdown paragraphs.
func withoutCalloutTitles(markdown string) string {
	if !strings.Contains(markdown, "[!") {
		return markdown
	}
	return calloutStartRegex.ReplaceAllString(markdown, ">")
}

// Only recognize callout headers outside code. Once a callout is extracted,
// its title and unquoted body have independent Markdown code boundaries.
func (r *Renderer) processCallouts(md goldmark.Markdown, content string, trusted *trustedChunks) string {
	if !calloutStartRegex.MatchString(content) {
		return r.processMedia(md, content, trusted)
	}
	// A code span cannot cross a callout boundary. Protect block code
	// first, then parse inline code separately in each title and body.
	protected, restoreCode := protectCode(md, content, false)
	lines := strings.Split(protected, "\n")
	var result []string
	i, start := 0, 0
	flushProse := func() {
		if start < i {
			prose := strings.Join(lines[start:i], "\n")
			result = append(result, r.processMedia(md, restoreCode.Replace(prose), trusted))
		}
	}

	for i < len(lines) {
		line := lines[i]

		// Check if this line starts a callout
		matches := calloutStartRegex.FindStringSubmatch(line)
		if matches != nil {
			flushProse()
			calloutType := strings.ToLower(matches[1])
			customTitle := ""
			if len(matches) > 2 {
				customTitle = strings.TrimSpace(matches[2])
			}

			// Get callout info or use defaults
			info, ok := calloutTypes[calloutType]
			if !ok {
				// calloutStartRegex matches \w+, which is ASCII-only in Go,
				// so upper-casing the first byte is safe.
				info = struct {
					title string
					icon  string
				}{strings.ToUpper(calloutType[:1]) + calloutType[1:], "📌"}
			}

			// Use custom title if provided
			title := info.title
			if customTitle != "" {
				title = customTitle
			}

			// Collect all content lines (lines starting with >)
			var contentLines []string
			i++
			for i < len(lines) {
				if strings.HasPrefix(lines[i], ">") {
					// Check if this line starts a new callout
					if calloutStartRegex.MatchString(lines[i]) {
						break
					}
					// Remove the leading > and optional space
					contentLine := strings.TrimPrefix(lines[i], ">")
					contentLine = strings.TrimPrefix(contentLine, " ")
					contentLines = append(contentLines, contentLine)
					i++
				} else if strings.TrimSpace(lines[i]) == "" {
					// Empty line might continue the callout if next line has > but is not a new callout
					if i+1 < len(lines) && strings.HasPrefix(lines[i+1], ">") && !calloutStartRegex.MatchString(lines[i+1]) {
						contentLines = append(contentLines, "")
						i++
					} else {
						break
					}
				} else {
					break
				}
			}

			// Build the callout HTML (calloutType is regex-restricted to \w+;
			// the title is author text, so escape it in escape mode)
			title = r.processMedia(md, restoreCode.Replace(title), trusted)
			if trusted != nil {
				title = stdhtml.EscapeString(title)
				// Media embeds were escaped and wrapped before the title. Resolve
				// them here so the stored wrapper never contains another token.
				if strings.Contains(title, trusted.prefix) {
					title = trusted.restore(title)
				}
			}
			body := restoreCode.Replace(strings.Join(contentLines, "\n"))
			calloutContent := r.processMedia(md, body, trusted)
			open := fmt.Sprintf(
				"<div class=\"lp-callout lp-callout-%s\">\n<div class=\"lp-callout-title\"><span class=\"lp-callout-icon\">%s</span> %s</div>\n<div class=\"lp-callout-content\">",
				calloutType,
				info.icon,
				title,
			)
			const closing = "</div>\n</div>"
			var calloutHTML string
			if trusted != nil {
				calloutHTML = trusted.wrap(open) + "\n\n" + calloutContent + "\n\n" + trusted.wrap(closing)
			} else {
				calloutHTML = open + "\n\n" + calloutContent + "\n\n" + closing
			}
			result = append(result, calloutHTML)
			start = i
		} else {
			i++
		}
	}
	flushProse()
	return strings.Join(result, "\n")
}

// isVideoFile checks if a filename has a video extension
func isVideoFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".mp4", ".webm", ".ogv", ".mov":
		return true
	}
	return false
}

// isAudioFile checks if a filename has an audio extension
func isAudioFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".mp3", ".wav", ".ogg", ".m4a", ".flac":
		return true
	}
	return false
}

// resolveMediaSrc resolves an Obsidian embed filename to a URL path.
// Bare filenames get routed to a media-specific default under /static/.
// Paths (e.g. "static/video.mp4") get a leading slash only.
func resolveMediaSrc(filename, basePath string) string {
	cleaned := filepath.ToSlash(filepath.Clean(filename))
	cleaned = strings.TrimPrefix(cleaned, "/")

	var src string
	if strings.Contains(cleaned, "/") {
		src = "/" + cleaned
	} else {
		switch {
		case isVideoFile(cleaned):
			src = "/static/video/" + cleaned
		case isAudioFile(cleaned):
			src = "/static/audio/" + cleaned
		default:
			src = "/static/images/" + cleaned
		}
	}

	// Embed names are filesystem paths. A literal #, ? or % belongs to the
	// filename, while slashes and the configured URL prefix stay intact.
	parts := strings.Split(src, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	src = strings.Join(parts, "/")

	if basePath != "" && basePath != "/" {
		src = basePath + src
	}
	return src
}

// processObsidianImagesProtected converts Obsidian image/video/audio embeds (assumes code blocks already protected).
// When trusted is non-nil (escape mode), the generated embed HTML is emitted
// as trusted placeholder tokens with author-controlled values escaped.
func (r *Renderer) processObsidianImagesProtected(content string, trusted *trustedChunks, restoreCode *strings.Replacer) string {
	return obsidianImageRegex.ReplaceAllStringFunc(content, func(match string) string {
		submatches := obsidianImageRegex.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match
		}

		filename := strings.TrimSpace(submatches[1])
		alt := filepath.Base(filename) // Use just the filename for alt text
		width := 0

		if len(submatches) > 2 && submatches[2] != "" {
			pipeValue := strings.TrimSpace(submatches[2])
			if w, err := strconv.Atoi(pipeValue); err == nil {
				width = w
			} else {
				alt = pipeValue
			}
		}

		src := resolveMediaSrc(restoreCode.Replace(filename), r.options.BasePath)

		// The HTML-emitting branches below interpolate author-controlled
		// values into trusted HTML that bypasses the raw-HTML escaper, so in
		// escape mode escape those values and wrap the result in a trusted
		// placeholder. The markdown-image fallback is left untouched —
		// goldmark escapes it itself.
		emitHTML := func(format, src, alt string, args ...interface{}) string {
			if trusted == nil {
				return fmt.Sprintf(format, append([]interface{}{src, alt}, args...)...)
			}
			// Stored embeds, including those nested in callout titles, will
			// not be visited by the later Markdown code restoration pass.
			src = stdhtml.EscapeString(src)
			alt = stdhtml.EscapeString(restoreCode.Replace(alt))
			return trusted.wrap(fmt.Sprintf(format, append([]interface{}{src, alt}, args...)...))
		}

		if isVideoFile(filename) {
			return emitHTML(`<div class="lp-video-local"><video controls playsinline preload="metadata"><source src="%s">%s</video></div>`, src, alt)
		}
		if isAudioFile(filename) {
			return emitHTML(`<audio controls preload="metadata"><source src="%s">%s</audio>`, src, alt)
		}
		if width > 0 {
			return emitHTML(`<img src="%s" alt="%s" width="%d">`, src, alt, width)
		}
		return fmt.Sprintf("![%s](%s)", alt, src)
	})
}

// protectMarkdownCode uses Goldmark's source offsets so the embed and callout
// passes see the same code boundaries as the final Markdown renderer. Keep
// container prefixes and line endings in place for callouts containing code.
func protectMarkdownCode(md goldmark.Markdown, content string) (string, *strings.Replacer) {
	return protectCode(md, content, true)
}

func protectCode(md goldmark.Markdown, content string, inline bool) (string, *strings.Replacer) {
	doc := md.Parser().Parse(gmtext.NewReader([]byte(content)))
	var segments []gmtext.Segment
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.CodeSpan:
			if !inline {
				return ast.WalkSkipChildren, nil
			}
			for child := node.FirstChild(); child != nil; child = child.NextSibling() {
				segments = append(segments, child.(*ast.Text).Segment)
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			if fence, ok := node.(*ast.FencedCodeBlock); ok && fence.Info != nil {
				segments = append(segments, fence.Info.Segment)
			}
			lines := node.Lines()
			for i := 0; i < lines.Len(); i++ {
				segments = append(segments, lines.At(i))
			}
		}
		return ast.WalkContinue, nil
	})
	if len(segments) == 0 {
		return content, strings.NewReplacer()
	}

	// Footnote definitions may have moved to the end of the syntax tree.
	slices.SortFunc(segments, func(a, b gmtext.Segment) int { return a.Start - b.Start })
	tokens := newTrustedChunks()
	var out strings.Builder
	var pairs []string
	last := 0
	for _, seg := range segments {
		code := strings.TrimRight(content[seg.Start:seg.Stop], "\r\n")
		if code == "" {
			continue
		}
		token := tokens.wrap(code)
		out.WriteString(content[last:seg.Start])
		out.WriteString(token)
		pairs = append(pairs, token, code)
		last = seg.Start + len(code)
	}
	out.WriteString(content[last:])
	return out.String(), strings.NewReplacer(pairs...)
}

// processPostMarkdown combines all post-markdown HTML processing in one function
func (r *Renderer) processPostMarkdown(html string) string {
	// Convert mermaid code blocks to divs for client-side rendering.
	// In escape mode the diagram source stays HTML-escaped inside the div
	// (unescaping it would reintroduce live author HTML).
	result := processMermaidBlocks(html, !r.escapeRawHTML)
	// Process external links
	result = r.processExternalLinks(result)
	// Add lazy loading to images
	result = processLazyImages(result)
	// Wrap images in links to their source
	result = processImageLinks(result)
	return result
}

// processImageLinks wraps each image that is not already inside a link in
// <a class="lp-image-link" href="SRC" target="_blank" rel="noopener">, so
// readers can open the full-size file in a new tab. Images the author linked
// by hand and images without a usable src are left as written. The anchor is
// emitted after external-link processing so an image hosted elsewhere never
// gets the external-link affordance.
func processImageLinks(input string) string {
	if !strings.Contains(input, "<img") {
		return input
	}

	// A link label can contain text, formatting and several images. Track its
	// boundaries without reserializing the surrounding Markdown or raw HTML.
	z := xhtml.NewTokenizer(strings.NewReader(input))
	var b strings.Builder
	inLink := false
	last, offset := 0, 0
	for {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			break
		}
		start := offset
		offset += len(z.Raw())
		if kind != xhtml.StartTagToken && kind != xhtml.EndTagToken && kind != xhtml.SelfClosingTagToken {
			continue
		}
		name, _ := z.TagName()
		if string(name) == "a" {
			// A legacy <a name="..."> bookmark is not a link and may
			// have no closing tag.
			_, linked := tokenAttribute(z, "href")
			inLink = kind == xhtml.StartTagToken && linked
			continue
		}
		if inLink || string(name) != "img" || kind == xhtml.EndTagToken {
			continue
		}
		src, _ := tokenAttribute(z, "src")
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		b.WriteString(input[last:start])
		b.WriteString(`<a class="lp-image-link" href="`)
		b.WriteString(stdhtml.EscapeString(src))
		b.WriteString(`" target="_blank" rel="noopener">`)
		b.WriteString(input[start:offset])
		b.WriteString(`</a>`)
		last = offset
	}
	if last == 0 {
		return input
	}
	b.WriteString(input[last:])
	return b.String()
}

func tokenAttribute(z *xhtml.Tokenizer, name string) (string, bool) {
	for {
		key, value, more := z.TagAttr()
		if string(key) == name {
			return string(value), true
		}
		if !more {
			return "", false
		}
	}
}

// processMermaidBlocks converts mermaid code blocks into divs for client-side rendering
func processMermaidBlocks(html string, unescapeEntities bool) string {
	return mermaidRegex.ReplaceAllStringFunc(html, func(match string) string {
		submatches := mermaidRegex.FindStringSubmatch(match)
		// Content is in group 1 or group 2 depending on which pattern matched
		content := submatches[1]
		if content == "" {
			content = submatches[2]
		}
		if unescapeEntities {
			// Unescape HTML entities back to raw text for Mermaid.js
			content = strings.ReplaceAll(content, "&amp;", "&")
			content = strings.ReplaceAll(content, "&lt;", "<")
			content = strings.ReplaceAll(content, "&gt;", ">")
			content = strings.ReplaceAll(content, "&#34;", `"`)
			content = strings.ReplaceAll(content, "&quot;", `"`)
			content = strings.ReplaceAll(content, "&#39;", `'`)
			content = strings.ReplaceAll(content, "&#x27;", `'`)
			content = strings.ReplaceAll(content, "&apos;", `'`)
		}
		return `<div class="mermaid">` + content + `</div>`
	})
}

// Preserve inline formatting and escaped attributes byte for byte. Decorate
// only text links, leaving linked images and custom anchors untouched.
func (r *Renderer) processExternalLinks(input string) string {
	if !strings.Contains(input, `<a href="http`) {
		return input
	}
	z := xhtml.NewTokenizer(strings.NewReader(input))
	var b strings.Builder
	offset, last, open, body := 0, 0, -1, 0
	var attrs []string
	hasText := false
	for {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			break
		}
		start := offset
		offset += len(z.Raw())
		switch kind {
		case xhtml.TextToken:
			if open >= 0 && strings.TrimSpace(input[start:offset]) != "" {
				hasText = true
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "a":
				open = -1
				attrs = externalLinkOpen.FindStringSubmatch(input[start:offset])
				if attrs != nil {
					open = start
					body = offset
					hasText = false
				}
			case "img", "picture", "svg", "video", "audio":
				open = -1
			}
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			if string(name) != "a" || open < 0 {
				continue
			}
			if hasText {
				b.WriteString(input[last:open])
				b.WriteString(`<a class="lp-external" ` + attrs[1] + ` target="_blank" rel="noopener"` + attrs[2] + ">")
				b.WriteString(input[body:start])
				b.WriteString(" ↗</a>")
				last = offset
			}
			open = -1
		}
	}
	if last == 0 {
		return input
	}
	b.WriteString(input[last:])
	return b.String()
}

// processLazyImages adds lazy loading attributes to all images
func processLazyImages(html string) string {
	return imgTagFullRegex.ReplaceAllStringFunc(html, func(match string) string {
		// Don't add if already has loading attribute
		if strings.Contains(match, "loading=") {
			return match
		}
		// Insert loading="lazy" decoding="async" before the closing >
		attrs := imgTagFullRegex.FindStringSubmatch(match)
		if len(attrs) < 2 {
			return match
		}
		return `<img ` + attrs[1] + ` loading="lazy" decoding="async">`
	})
}

// RenderPages renders HTML content for all pages in parallel, creating a
// resolver if needed. Warnings include the source path when available and
// are sorted so worker scheduling does not affect diagnostic output.
func RenderPages(pages []*Page, enableWikilinks bool, resolver *LinkResolver, basePath string) []string {
	if len(pages) == 0 {
		return nil
	}

	if resolver == nil {
		resolver = NewLinkResolver(pages)
	}
	return NewRenderer(resolver, enableWikilinks, basePath).RenderPages(pages)
}

// RenderPages updates the supplied pages in parallel using this renderer's
// resolver, which can include other pages during incremental builds.
func (r *Renderer) RenderPages(pages []*Page) []string {
	numWorkers := runtime.NumCPU()
	if numWorkers > len(pages) {
		numWorkers = len(pages)
	}

	pageChan := make(chan *Page, len(pages))
	var wg sync.WaitGroup
	var warningsMu sync.Mutex
	var allWarnings []string

	// Start workers
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for page := range pageChan {
				html, warnings := r.RenderPage(page)
				page.HTMLContent = html

				page.UpdateReadingTime()
				if len(warnings) > 0 {
					if page.SourcePath != "" {
						for i, warning := range warnings {
							warnings[i] = page.SourcePath + ": " + warning
						}
					}
					warningsMu.Lock()
					allWarnings = append(allWarnings, warnings...)
					warningsMu.Unlock()
				}
			}
		}()
	}

	// Send pages to workers
	for _, page := range pages {
		pageChan <- page
	}
	close(pageChan)

	// Wait for all workers
	wg.Wait()
	slices.Sort(allWarnings)
	return allWarnings
}
