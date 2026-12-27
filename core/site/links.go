package site

import (
	"github.com/shivamx96/leafpress/core/config"
	"github.com/shivamx96/leafpress/core/content"
)

// BuildPageLinks keeps graph and backlink relationships in sync with the
// wiki-links rendered on each page, including pages reused in preview.
func BuildPageLinks(pages []*content.Page, resolver *content.LinkResolver, features config.Features) {
	for _, p := range pages {
		p.SectionPreviews = nil
		p.Backlinks = nil
		p.OutLinks = nil
	}
	if !features.Wikilinks {
		return
	}
	if resolver == nil {
		resolver = content.NewLinkResolver(pages)
	}
	if features.Backlinks {
		content.BuildBacklinks(pages, resolver)
	} else {
		content.PopulateOutLinks(pages)
	}
	// Section homes are absent from search-index.json. Keep only the
	// sections linked on each page, including reverse links. Their escaped
	// descriptions are ready by the time the HTML templates run.
	for _, p := range pages {
		addSection := func(target *content.Page) {
			if target == nil || !target.IsIndex {
				return
			}
			if p.SectionPreviews == nil {
				p.SectionPreviews = make(map[string]*content.Page)
			}
			p.SectionPreviews[target.Slug] = target
		}
		for _, link := range p.OutLinks {
			addSection(resolver.Resolve(link).Page)
		}
		for _, source := range p.Backlinks {
			addSection(source)
		}
	}
}
