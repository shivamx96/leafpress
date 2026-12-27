package content

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var outputTagNameRegex = regexp.MustCompile(`^[\p{L}\p{N}_-]+$`)

// ValidateSlug checks the shared filesystem and URL contract. Empty denotes
// the site root. Keep Unicode names, but reject ambiguous URL syntax and names
// that cannot be materialized consistently on supported operating systems.
func ValidateSlug(slug string) error {
	if slug == "" {
		return nil
	}
	if !utf8.ValidString(slug) {
		return fmt.Errorf("slug must be valid UTF-8")
	}
	for _, r := range slug {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("?#%&\"'<>\\:*|", r) {
			return fmt.Errorf("slug contains unsupported character %q; use letters, numbers, hyphens, underscores, or dots", r)
		}
	}
	for _, segment := range strings.Split(slug, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.HasSuffix(segment, ".") {
			return fmt.Errorf("slug contains invalid path segment %q", segment)
		}
		// Windows device names stay reserved even with a filename extension.
		base, _, _ := strings.Cut(strings.ToUpper(segment), ".")
		reserved := base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || base == "CONIN$" || base == "CONOUT$"
		if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
			suffix := strings.TrimPrefix(strings.TrimPrefix(base, "COM"), "LPT")
			reserved = reserved || (len([]rune(suffix)) == 1 && strings.ContainsAny(suffix, "123456789¹²³"))
		}
		if reserved {
			return fmt.Errorf("slug contains reserved Windows path segment %q", segment)
		}
	}
	return nil
}

// Compare canonical equivalents on every platform, including filesystems
// where both spellings can coexist. Keep the original slug for publication.
func routeKey(route string) string {
	return norm.NFC.String(strings.ToLower(norm.NFC.String(route)))
}

// ValidateOutputRoutes rejects page sets whose generated HTML would claim the
// same URL more than once. Besides duplicate page slugs, this accounts for
// section indexes synthesized for directories and tag pages synthesized from
// metadata.
func ValidateOutputRoutes(pages []*Page) error {
	claims := make(map[string]string)
	sections := make(map[string]bool)
	tags := make(map[string]bool)
	claim := func(route, owner string) error {
		route = strings.Trim(route, "/")
		if err := ValidateSlug(route); err != nil {
			return fmt.Errorf("%s has invalid output route %q: %w", owner, route, err)
		}
		key := routeKey(route)
		if previous, exists := claims[key]; exists && previous != owner {
			return fmt.Errorf("output route %q is claimed by both %s and %s", displayRoute(route), previous, owner)
		}
		claims[key] = owner
		return nil
	}

	// Folders whose names clean to the same URL ("Field Notes" and
	// "Field-Notes") would silently merge into one section.
	folders := make(map[string]string)
	for _, page := range pages {
		if page == nil || page.SourcePath == "" {
			continue
		}
		slugParts := strings.Split(page.Slug, "/")
		folderCount := len(slugParts) - 1
		if page.IsIndex {
			folderCount = len(slugParts)
		}
		for i := 1; i <= folderCount; i++ {
			section := strings.Join(slugParts[:i], "/")
			name, ok := FolderName(section, page)
			if !ok {
				break
			}
			if previous, exists := folders[section]; exists && previous != name {
				return fmt.Errorf("folders %q and %q both publish at %s; rename one of them", previous, name, displayRoute(section))
			}
			folders[section] = name
		}
	}

	indexBySection := make(map[string]bool)
	for _, page := range pages {
		if page == nil {
			continue
		}
		if err := ValidateSlug(page.Slug); err != nil {
			err = fmt.Errorf("%s has invalid slug %q: %w", pageRouteOwner(page), page.Slug, err)
			if page.SourcePath != "" {
				return fmt.Errorf("%w; rename the file or folder, or set a different slug in the page's frontmatter", err)
			}
			return err
		}
		if err := claim(page.Slug, pageRouteOwner(page)); err != nil {
			if page.SourcePath != "" {
				// Cleaned filenames can meet: "My Note.md" and "My-Note.md".
				return fmt.Errorf("%w; rename one of the files or give one a different slug in its frontmatter", err)
			}
			return err
		}
		if page.IsIndex {
			indexBySection[page.Slug] = true
			sections[routeKey(page.Slug)] = true
		}
	}

	// Every ancestor needs a section home, even above an empty explicit index.
	for _, page := range pages {
		if page == nil {
			continue
		}
		for section := path.Dir(page.Slug); section != "."; section = path.Dir(section) {
			if !indexBySection[section] {
				if err := claim(section, fmt.Sprintf("generated section %q", section)); err != nil {
					return err
				}
			}
			sections[routeKey(section)] = true
		}
	}

	seenTags := make(map[string]bool)
	for _, page := range pages {
		if page == nil {
			continue
		}
		for _, tag := range page.Tags {
			if !outputTagNameRegex.MatchString(tag) {
				return fmt.Errorf("%s has invalid tag %q: tags may only contain letters, digits, underscores, and hyphens", pageRouteOwner(page), tag)
			}
			tag = strings.ToLower(tag)
			if seenTags[tag] {
				continue
			}
			seenTags[tag] = true
			if err := claim("tags", "generated tag index"); err != nil {
				return err
			}
			if err := claim(path.Join("tags", tag), fmt.Sprintf("generated tag %q", tag)); err != nil {
				return err
			}
			tags[routeKey(tag)] = true
		}
	}

	return rejectReservedFileRoutes(claims, sections, tags)
}

// rootArtifacts are the files leafpress writes at the site root beside
// index.html. A page whose route names one of them (feed.xml.md publishing at
// /feed.xml/) would turn that file into a directory.
var rootArtifacts = []string{
	"index.html", "feed.xml", "sitemap.xml", "robots.txt", "404.html",
	"graph.json", "search-index.json", "style.css",
}

// rejectReservedFileRoutes fails when a claimed route is, or sits beneath,
// a file leafpress generates: every route's own index.html, the root
// artifacts, each section's feed.xml, and each tag's feed.xml. Routes are
// directories on disk, so such a claim cannot coexist with the file. The
// check is unconditional: it does not matter whether a feature that writes
// the file is enabled, a page named feed.xml is never what the author meant.
func rejectReservedFileRoutes(claims map[string]string, sections, tags map[string]bool) error {
	reserved := make(map[string]string)
	for _, name := range rootArtifacts {
		reserved[name] = name
	}
	for route := range claims {
		if route != "" {
			reserved[route+"/index.html"] = route + "/index.html"
		}
	}
	for section := range sections {
		if section != "" {
			reserved[section+"/feed.xml"] = section + "/feed.xml"
		}
	}
	for tag := range tags {
		reserved["tags/"+tag+"/feed.xml"] = "tags/" + tag + "/feed.xml"
	}

	// Deterministic order so the same input always reports the same route.
	keys := make([]string, 0, len(claims))
	for key := range claims {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "" {
			continue
		}
		// Walk every prefix of the route: a page at /feed.xml/deep/ is
		// just as impossible as one at /feed.xml/.
		segments := strings.Split(key, "/")
		for i := 1; i <= len(segments); i++ {
			prefix := strings.Join(segments[:i], "/")
			file, ok := reserved[prefix]
			if !ok {
				continue
			}
			owner := claims[key]
			err := fmt.Errorf("%s publishes at %s, which is where leafpress writes the generated file %s", owner, displayRoute(key), file)
			if strings.HasPrefix(owner, "page \"") && strings.HasSuffix(owner, ".md\"") {
				return fmt.Errorf("%w; rename the file or set a different slug in the page's frontmatter", err)
			}
			return err
		}
	}
	return nil
}

func pageRouteOwner(page *Page) string {
	if page.SourcePath != "" {
		return fmt.Sprintf("page %q", filepathToSlash(page.SourcePath))
	}
	return fmt.Sprintf("page with slug %q", page.Slug)
}

func displayRoute(route string) string {
	if route == "" {
		return "/"
	}
	return "/" + route + "/"
}

func filepathToSlash(value string) string {
	return strings.ReplaceAll(value, `\`, "/")
}
