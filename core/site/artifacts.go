// Package site generates the non-page artifacts of a leafpress site without
// touching the filesystem. The CLI writes these bytes to disk; embedders such
// as leafpress-render return the same bytes through their own transport.
package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shivamx96/leafpress/core/config"
	"github.com/shivamx96/leafpress/core/content"
	"github.com/shivamx96/leafpress/core/templates"
)

// GraphNode is the public graph.json node shape.
type GraphNode struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	URL    string   `json:"url"`
	Growth string   `json:"growth,omitempty"`
	Tags   []string `json:"tags,omitempty"`
}

// GraphEdge is the public graph.json edge shape.
type GraphEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// Graph is the public graph.json shape.
type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// SearchEntry is one public search-index.json record.
type SearchEntry struct {
	Title   string   `json:"title"`
	URL     string   `json:"url"`
	Content string   `json:"content"`
	Tags    []string `json:"tags,omitempty"`
}

// GraphSearch returns the exact JSON artifacts used by the CLI. A disabled
// artifact is returned as an empty string.
//
// genSearch controls emission of search-index.json. Production call sites
// always pass true: the file is shared by the optional search UI and by
// hover link previews (which are not gated on cfg.Search).
func GraphSearch(
	pages []*content.Page,
	resolver *content.LinkResolver,
	basePath string,
	genGraph bool,
	genSearch bool,
) (graphJSON string, searchJSON string, err error) {
	if !genGraph && !genSearch {
		return "", "", nil
	}

	// The graph client iterates both collections, even in a new garden
	// where there are no connections yet.
	graph := Graph{Nodes: []GraphNode{}, Edges: []GraphEdge{}}
	var searchIndex []SearchEntry
	for _, page := range pages {
		if genGraph {
			graph.Nodes = append(graph.Nodes, GraphNode{
				ID:     page.Slug,
				Title:  page.Title,
				URL:    basePath + page.Permalink,
				Growth: page.Growth,
				Tags:   page.Tags,
			})
			seenTargets := make(map[string]struct{})
			for _, target := range page.OutLinks {
				if result := resolver.Resolve(target); result.Page != nil && result.Page != page {
					if _, seen := seenTargets[result.Page.Slug]; seen {
						continue
					}
					seenTargets[result.Page.Slug] = struct{}{}
					graph.Edges = append(graph.Edges, GraphEdge{
						Source: page.Slug,
						Target: result.Page.Slug,
					})
				}
			}
		}

		if genSearch && !page.IsIndex {
			searchIndex = append(searchIndex, SearchEntry{
				Title:   page.Title,
				URL:     basePath + page.Permalink,
				Content: page.PlainContent(),
				Tags:    page.Tags,
			})
		}
	}

	if genGraph {
		graphJSON, err = encodeJSON(graph)
		if err != nil {
			return "", "", err
		}
	}
	if genSearch {
		searchJSON, err = encodeJSON(searchIndex)
		if err != nil {
			return "", "", err
		}
	}
	return graphJSON, searchJSON, nil
}

// Robots returns robots.txt with the canonical sitemap URL when available.
func Robots(baseURL string) string {
	if baseURL != "" {
		return fmt.Sprintf(
			"User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n",
			strings.TrimSuffix(baseURL, "/"),
		)
	}
	return "User-agent: *\nAllow: /\n"
}

// Sitemap returns sitemap.xml using the CLI's page and last-modified rules.
func Sitemap(pages []*content.Page, baseURL string) string {
	baseURL = strings.TrimSuffix(baseURL, "/")
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	sb.WriteString("\n")
	sb.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	sb.WriteString("\n")
	// Section homes are real public routes, but must not enter authored-note
	// indexes (search, graph, backlinks, or RSS items).
	children, indexes := GroupSections(pages)
	sitemapPages := append([]*content.Page(nil), pages...)
	dirs := make([]string, 0, len(children))
	for dir := range children {
		if dir != "" && indexes[dir] == nil {
			dirs = append(dirs, dir)
		}
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		sitemapPages = append(sitemapPages, autoSectionEntry(dir, children[dir]))
	}
	for _, page := range sitemapPages {
		loc := page.Permalink
		if baseURL != "" {
			loc = baseURL + page.Permalink
		}
		var lastmod string
		if page.HasModified() {
			lastmod = page.Modified.Format("2006-01-02")
		} else if !page.Date.IsZero() {
			lastmod = page.Date.Format("2006-01-02")
		}
		sb.WriteString("  <url>\n")
		sb.WriteString(fmt.Sprintf("    <loc>%s</loc>\n", escapeXML(loc)))
		if lastmod != "" {
			sb.WriteString(fmt.Sprintf("    <lastmod>%s</lastmod>\n", lastmod))
		}
		sb.WriteString("  </url>\n")
	}
	sb.WriteString("</urlset>\n")
	return sb.String()
}

// Feed is one generated RSS document. Path is the site-relative output path
// ("feed.xml", "posts/feed.xml", "tags/idea/feed.xml").
type Feed struct {
	Path    string
	Content string
}

// Feeds returns every RSS document for the garden: the global feed.xml, one
// feed beside each section home, and one beside each tag page. The order is
// deterministic (global, then sections alphabetically, then tags
// alphabetically). A section feed covers every page beneath its directory,
// nested sections included, so subscribing to /posts/feed.xml follows the
// whole folder. A tag feed covers the pages listed on that tag's page. Every
// feed shares the global feed's item rules: newest first, at most 20 items,
// index pages excluded. now is passed through to RSS.
func Feeds(pages []*content.Page, siteData templates.SiteData, baseURL string, now time.Time) []Feed {
	baseURL = strings.TrimSuffix(baseURL, "/")
	feeds := []Feed{{Path: "feed.xml", Content: RSS(pages, siteData, baseURL, now)}}

	children, indexBySection := GroupSections(pages)
	sections := make(map[string]bool, len(children)+len(indexBySection))
	for dir := range children {
		if dir != "" {
			sections[dir] = true
		}
	}
	for dir := range indexBySection {
		if dir != "" {
			sections[dir] = true
		}
	}
	sectionDirs := make([]string, 0, len(sections))
	for dir := range sections {
		sectionDirs = append(sectionDirs, dir)
	}
	sort.Strings(sectionDirs)
	for _, dir := range sectionDirs {
		members := make([]*content.Page, 0)
		for _, page := range pages {
			if !page.IsIndex && strings.HasPrefix(page.Slug, dir+"/") {
				members = append(members, page)
			}
		}
		title := sectionTitle(dir, pages)
		if index := indexBySection[dir]; index != nil && index.Title != "" {
			title = index.Title
		}
		feeds = append(feeds, Feed{
			Path: dir + "/feed.xml",
			Content: renderFeed(feedChannel{
				path:        dir + "/feed.xml",
				link:        baseURL + "/" + dir + "/",
				title:       title + " | " + siteData.Title,
				description: title + " - " + siteData.Title,
			}, members, baseURL, now),
		})
	}

	pagesByTag := make(map[string][]*content.Page)
	for _, page := range pages {
		seen := make(map[string]bool)
		for _, tag := range page.Tags {
			key := strings.ToLower(tag)
			if seen[key] {
				continue
			}
			seen[key] = true
			pagesByTag[key] = append(pagesByTag[key], page)
		}
	}
	tags := make([]string, 0, len(pagesByTag))
	for tag := range pagesByTag {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	for _, tag := range tags {
		feeds = append(feeds, Feed{
			Path: "tags/" + tag + "/feed.xml",
			Content: renderFeed(feedChannel{
				path:        "tags/" + tag + "/feed.xml",
				link:        baseURL + "/tags/" + tag + "/",
				title:       "#" + tag + " | " + siteData.Title,
				description: "Pages tagged with #" + tag + " - " + siteData.Title,
			}, pagesByTag[tag], baseURL, now),
		})
	}
	return feeds
}

// RSS returns the global feed.xml. now is used only when no page supplies a
// date; pass a zero value for normal wall-clock behavior or a fixed time in
// tests.
func RSS(pages []*content.Page, siteData templates.SiteData, baseURL string, now time.Time) string {
	baseURL = strings.TrimSuffix(baseURL, "/")
	description := siteData.Title
	if siteData.Author != "" {
		description = siteData.Author + "'s digital garden"
	}
	return renderFeed(feedChannel{
		path:        "feed.xml",
		link:        baseURL,
		title:       siteData.Title,
		description: description,
	}, pages, baseURL, now)
}

// feedChannel describes one RSS channel. path is the feed's site-relative
// output path and link is the absolute URL of the listing it mirrors; both
// are omitted from the document when baseURL is empty.
type feedChannel struct {
	path        string
	link        string
	title       string
	description string
}

// renderFeed writes an RSS 2.0 document for pages: index pages are dropped,
// the rest are ordered newest first (modified date over created date, slug as
// a tiebreaker) and capped at 20 items.
func renderFeed(channel feedChannel, pages []*content.Page, baseURL string, now time.Time) string {
	feedPages := make([]*content.Page, 0, len(pages))
	for _, page := range pages {
		if !page.IsIndex {
			feedPages = append(feedPages, page)
		}
	}
	sort.SliceStable(feedPages, func(i, j int) bool {
		dateI := effectiveDate(feedPages[i])
		dateJ := effectiveDate(feedPages[j])
		if dateI.Equal(dateJ) {
			return feedPages[i].Slug < feedPages[j].Slug
		}
		return dateI.After(dateJ)
	})
	if len(feedPages) > 20 {
		feedPages = feedPages[:20]
	}
	if now.IsZero() {
		now = time.Now()
	}
	lastBuild := now.Format(time.RFC1123Z)
	if len(feedPages) > 0 && !effectiveDate(feedPages[0]).IsZero() {
		lastBuild = effectiveDate(feedPages[0]).Format(time.RFC1123Z)
	}

	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	sb.WriteString("\n")
	sb.WriteString(`<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">`)
	sb.WriteString("\n  <channel>\n")
	sb.WriteString(fmt.Sprintf("    <title>%s</title>\n", escapeXML(channel.title)))
	if baseURL != "" {
		sb.WriteString(fmt.Sprintf("    <link>%s</link>\n", escapeXML(channel.link)))
		sb.WriteString(fmt.Sprintf(
			"    <atom:link href=\"%s/%s\" rel=\"self\" type=\"application/rss+xml\"/>\n",
			escapeXML(baseURL), escapeXML(channel.path),
		))
	}
	sb.WriteString(fmt.Sprintf("    <description>%s</description>\n", escapeXML(channel.description)))
	sb.WriteString(fmt.Sprintf("    <lastBuildDate>%s</lastBuildDate>\n", lastBuild))
	sb.WriteString("    <generator>leafpress</generator>\n")
	for _, page := range feedPages {
		link := page.Permalink
		if baseURL != "" {
			link = baseURL + page.Permalink
		}
		sb.WriteString("    <item>\n")
		sb.WriteString(fmt.Sprintf("      <title>%s</title>\n", escapeXML(page.Title)))
		sb.WriteString(fmt.Sprintf("      <link>%s</link>\n", escapeXML(link)))
		sb.WriteString(fmt.Sprintf("      <guid>%s</guid>\n", escapeXML(link)))
		if date := effectiveDate(page); !date.IsZero() {
			sb.WriteString(fmt.Sprintf("      <pubDate>%s</pubDate>\n", date.Format(time.RFC1123Z)))
		}
		description := page.PlainContent()
		if runes := []rune(description); len(runes) > 300 {
			description = string(runes[:300]) + "..."
		}
		if description != "" {
			sb.WriteString(fmt.Sprintf(
				"      <description>%s</description>\n",
				escapeXML(description),
			))
		}
		sb.WriteString("    </item>\n")
	}
	sb.WriteString("  </channel>\n</rss>\n")
	return sb.String()
}

// NotFound renders the shared 404 page template.
func NotFound(tmpl *templates.Templates, siteData templates.SiteData) (string, error) {
	var buf bytes.Buffer
	if err := tmpl.RenderNotFound(&buf, templates.NotFoundData{Site: siteData}); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Styles combines leafpress's embedded base and selected theme stylesheets,
// the theme's self-hosted @font-face rules, and the optional contents of the
// CLI's style.css (or the renderer's styleCSS input). Font rules live here
// rather than in each page head so they are downloaded once and cached; their
// URLs are site-relative, which resolves correctly because this stylesheet is
// served from the site root.
func Styles(userCSS string, theme config.Theme) string {
	css := templates.CSSForPreset(theme.ResolvedPreset())
	if fontCSS := templates.FontCSS(theme); fontCSS != "" {
		css += "\n\n/* Self-hosted fonts */\n" + fontCSS
	}
	if userCSS != "" {
		css += "\n\n/* User Styles */\n" + userCSS
	}
	return css
}

func effectiveDate(page *content.Page) time.Time {
	if page.HasModified() {
		return page.Modified
	}
	return page.Date
}

func encodeJSON(value any) (string, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func escapeXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	s = strings.ReplaceAll(s, "'", "&apos;")
	return s
}
