package site

import (
	"strings"

	"github.com/shivamx96/leafpress/core/content"
	"github.com/shivamx96/leafpress/core/templates"
	"golang.org/x/net/html"
)

// Use the exact rendered IDs, including those preserved when the TOC is
// hidden. Section introductions keep Goldmark's original heading IDs.
func pageHeadings(renderer *content.Renderer, p *content.Page, showTOC bool) []content.Heading {
	body := p.HTMLContent
	if body == "" {
		body, _ = renderer.RenderPage(p)
	}
	if !p.IsIndex {
		if p.TOC != nil {
			showTOC = *p.TOC
		}
		body, _ = templates.PrepareHeadings(body, showTOC)
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil
	}
	var headings []content.Heading
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
		default:
			continue
		}
		id := headingAttr(n, "id")
		var label strings.Builder
		for child := range n.Descendants() {
			if child.Type == html.TextNode && headingAttr(child.Parent, "class") != "lp-heading-anchor" {
				text := child.Data
				if headingAttr(child.Parent, "class") == "lp-external" {
					text = strings.TrimSuffix(text, " ↗")
				}
				label.WriteString(text)
			}
			if child.Type == html.ElementNode && headingAttr(child, "class") == "lp-heading-anchor" && headingAttr(child, "id") != "" {
				if id != "" {
					headings = append(headings, content.Heading{ID: id})
				}
				id = headingAttr(child, "id")
			}
		}
		if id != "" {
			headings = append(headings, content.Heading{ID: id, Text: strings.TrimSpace(label.String())})
		}
	}
	return headings
}

func headingAttr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
