package content

import "strings"

// Heading associates a rendered heading's visible text with its actual ID.
type Heading struct {
	Text, ID string
}

// IndexPageLinks parses outgoing links once and indexes only the headings
// they reference. Build the entire index before computing backlinks so
// cycles and input order have no effect.
func (renderer *Renderer) IndexPageLinks(pages []*Page, backlinks bool, read func(*Page) []Heading) {
	r := renderer.resolver
	PopulateOutLinks(pages)
	requested := make(map[*Page][]string)
	r.referring = make(map[*Page][]*Page)
	r.headings = nil
	for _, source := range pages {
		for _, target := range source.OutLinks {
			if !strings.Contains(target, "#") {
				continue
			}
			dest, fragment := r.destination(target, source)
			if dest.Page == nil || fragment == "" {
				continue
			}
			requested[dest.Page] = append(requested[dest.Page], fragment)
			// Even missing headings retain a dependency for preview updates.
			refs := r.referring[dest.Page]
			if len(refs) == 0 || refs[len(refs)-1] != source {
				r.referring[dest.Page] = append(refs, source)
			}
		}
	}
	index := make(map[*Page]map[string]string, len(r.referring))
	for p := range r.referring {
		headings := read(p)
		ids := make(map[string]string, len(headings))
		// Exact fragments (including duplicate suffixes) take priority.
		for _, h := range headings {
			ids[normalizeAlias(h.ID)] = h.ID
		}
		for _, h := range headings {
			if key := normalizeAlias(h.Text); key != "" && ids[key] == "" {
				ids[key] = h.ID
			}
		}
		// A copied Markdown heading can differ from its visible label.
		// Use the same typography and inline syntax as the destination.
		for _, fragment := range requested[p] {
			key := normalizeAlias(fragment)
			if ids[key] != "" || !strings.ContainsAny(fragment, "'\"-.~^*`_=&<>") {
				continue
			}
			body, _ := renderer.Render("## " + fragment)
			label, _ := renderedContent(body)
			if id := ids[normalizeAlias(label)]; id != "" {
				ids[key] = id
			}
		}
		index[p] = ids
	}
	r.headings = index
	if backlinks {
		r.buildBacklinks(pages)
	}
}

// HeadingReferrers returns pages whose links depend on this page's headings.
func (r *LinkResolver) HeadingReferrers(p *Page) []*Page { return r.referring[p] }

// A complete title such as "C#" continues to win over fragment syntax.
func (r *LinkResolver) destination(target string, current *Page) (ResolveResult, string) {
	result := r.resolvePage(target)
	if !result.Broken {
		return result, ""
	}
	name, fragment, ok := strings.Cut(target, "#")
	fragment = strings.TrimSpace(fragment)
	if !ok || fragment == "" {
		return result, ""
	}
	if name = strings.TrimSpace(name); name == "" {
		return ResolveResult{Page: current, Broken: current == nil}, fragment
	}
	// A title can itself contain a hash, as in [[C##Intro]].
	if i := strings.LastIndexByte(target, '#'); i > strings.IndexByte(target, '#') {
		if page := r.resolvePage(strings.TrimSpace(target[:i])); !page.Broken && strings.TrimSpace(target[i+1:]) != "" {
			return page, strings.TrimSpace(target[i+1:])
		}
	}
	return r.resolvePage(name), fragment
}

func (r *LinkResolver) resolveFrom(target string, current *Page) ResolveResult {
	result, fragment := r.destination(target, current)
	if fragment != "" && !result.Broken {
		result.Fragment = r.headings[result.Page][normalizeAlias(fragment)]
		if result.Fragment == "" {
			return ResolveResult{Broken: true}
		}
	}
	return result
}
