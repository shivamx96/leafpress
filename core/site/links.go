package site

import (
	"github.com/shivamx96/leafpress/core/config"
	"github.com/shivamx96/leafpress/core/content"
)

// BuildPageLinks keeps graph and backlink relationships in sync with the
// wiki-links rendered on each page, including pages reused in preview.
func BuildPageLinks(pages []*content.Page, resolver *content.LinkResolver, features config.Features) {
	if features.Wikilinks && features.Backlinks {
		content.BuildBacklinks(pages, resolver)
		return
	}
	for _, p := range pages {
		p.Backlinks = nil
		p.OutLinks = nil
	}
	if features.Wikilinks {
		content.PopulateOutLinks(pages)
	}
}
