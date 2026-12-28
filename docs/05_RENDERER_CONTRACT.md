# leafpress-render contract (v2)

`leafpress-render` is the filesystem-free leafpress build stack. It reads one
JSON object from stdin and writes one JSON object to stdout. The CLI and this
renderer share one configuration schema, templates, CSS, and generated-artifact
code; the transport is the only difference.

The v2 contract has a single guiding principle: **there is one configuration
schema.** What the CLI reads from `leafpress.json` on disk is exactly what the
renderer receives in its `config` field — same fields, same defaults, same
validation. The renderer envelope adds only what a filesystem build gets for
free (the pages, the stylesheet, the declared assets, and the hosting
identity).

## Contract versioning

Both `leafpress.json` and the renderer input carry `contractVersion`. It is
optional and defaults to the latest version (`2`). An unknown version is
rejected rather than guessed at. v1 (the `garden`/`config` dual-mode envelope)
is no longer supported.

## Configuration schema

This is the shared object: `leafpress.json` on disk, and the renderer's
`config` field on the wire. **Every field is optional and has a default**, so
`{}` is a valid configuration that renders the default site. Defaults reproduce
the historical `config.Default()` values.

```json
{
  "contractVersion": 2,
  "site": {
    "title": "My Garden",
    "description": "Notes grown in public",
    "author": "Garden Author",
    "footer": "",
    "baseURL": "https://example.com/notes",
    "image": "/static/uploads/social.jpg",
    "favicon": "/static/uploads/icon.png",
    "headExtra": ""
  },
  "theme": {
    "preset": "classic",
    "fontHeading": "Bricolage Grotesque",
    "fontBody": "Inter",
    "fontMono": "JetBrains Mono",
    "accent": "#50ac00",
    "navStyle": "base",
    "navActiveStyle": "base",
    "listColumns": 2
  },
  "features": {
    "graph": true,
    "search": true,
    "toc": true,
    "backlinks": true,
    "wikilinks": true,
    "subscript": false,
    "rss": true,
    "sharing": false
  },
  "navigation": {
    "mode": "automatic",
    "includeTags": false
  },
  "build": {
    "outputDir": "_site",
    "port": 3000,
    "ignore": []
  }
}
```

### Defaults

| Section | Field | Default |
| --- | --- | --- |
| `site` | `title` | `"My Garden"` |
| | `description`, `author`, `footer`, `baseURL`, `image`, `favicon`, `headExtra` | `""` |
| `theme` | `preset` | `"classic"` |
| | `fontHeading` / `fontBody` / `fontMono` | `"Bricolage Grotesque"` / `"Inter"` / `"JetBrains Mono"` |
| | `accent` | `"#50ac00"` |
| | `navStyle` / `navActiveStyle` | `"base"` / `"base"` |
| | `listColumns` | `2` |
| | `background` | light/dark theme defaults |
| `features` | `graph` `search` `toc` `backlinks` `wikilinks` `rss` | `true` |
| | `sharing` `subscript` | `false` |
| `navigation` | `mode` | `"automatic"` |
| | `includeTags` | `false` |
| | `items` | `[]` |
| `build` | `outputDir` / `port` | `"_site"` / `3000` |
| | `ignore` | `[]` |
| | `publish` | `"all"` (`"all"` or `"explicit"`) |
| top | `contractVersion` | `2` |

On mobile, bundled navigation uses a single-line site title, a visible search
button when enabled, and a Site menu disclosure for theme switching, graph,
and RSS. The theme control’s compact label reflects the preference: Auto for
system appearance, or Dark/Light for a saved override. Section links scroll horizontally. Sticky and glassy navigation measure
their rendered dimensions to maintain heading clearance and resize-aware spacing.
On mobile, scrolled glassy navigation shows only the brand, search, and menu
button. Its section links are available inside the Site menu in that state.
The floating mobile bar uses its own content-based width, capped at 24rem and
inset from the viewport, rather than matching the article container.

### `site`

Site identity and SEO. `baseURL` is the site's canonical **absolute** URL
(scheme + host + optional path). Trailing slashes are ignored when joining
page, asset and artifact paths to the base URL. The internal base path used for links is
derived from its path component — there is no separate path-prefix field, and
no second URL-shaped key with different meaning. `headExtra` is a trusted
owner escape hatch injected verbatim into `<head>` (see Trust boundary).

`image` is the default social-preview image. `favicon` is a single raster icon
(PNG, JPEG, or WebP); empty selects the built-in favicon set. Both paths must
start with `/`, have no scheme or host, no `..` segment, and no query or
fragment. Paths are relative to the site, so the configured base path is added
to favicon links and the canonical base URL to social-image URLs. No image is
fetched or converted; there is no ICO or SVG derivation.

A custom favicon produces one `icon` and one `apple-touch-icon` link to the
same file, replacing all three built-in links. Pages use their page image when
set, otherwise `site.image`; home, section-home, tag-index and tag pages use
`site.image`. Whenever an Open Graph image is emitted, a matching
`twitter:image` and `summary_large_image` card are emitted. Without an image,
the card remains `summary`.

`footer` is an optional plain-text copyright line, shared by the CLI and renderer.
Surrounding whitespace is trimmed; empty or whitespace-only text is unset.
After trimming, at most 200 Unicode runes are allowed; newlines and control
characters are rejected with an error naming `site.footer`. Output is HTML
escaped, with no HTML or Markdown interpretation. A set footer takes precedence
over `author`; otherwise the copyright line is `© {author}. All rights reserved.`
when an author is set.

### `theme`

`preset` selects a bundled visual theme (`"classic"`, `"aurora"`, `"paper"`, `"quiet"`, or `"terminal"`) and
defaults to `"classic"`. Unknown names are rejected with the available preset
list. The selected preset supplies
the initial fonts, accent, backgrounds, and navigation defaults; explicitly
provided config fields override them. Custom `fonts[]` declarations and all
values interpolated into the inline `<style>` block retain their existing
validation.

`listColumns` accepts `1`, `2`, or `3` and controls list-page columns on
desktop. List pages always collapse to one column at the mobile breakpoint.

Each `fonts[]` entry takes `family`, `file`, and optional `weight`, `style`,
`display`, and `unicodeRange`. `unicodeRange` is a CSS `unicode-range` list
such as `"U+0000-00FF, U+0131"`, for families split into subset files. The
renderer never downloads fonts: a family that is neither bundled nor declared
falls back to the system stack with a warning. The CLI downloads such
families from Google Fonts; a host that wants the same result declares the
files under `fonts[]` and supplies them as assets.

The shared base stylesheet owns the semantic type scale for page titles,
article headings, section headings, body copy, and component text. Presets may
change typefaces, weights, tracking, color, and composition, but should not
change those sizes or invert the hierarchy between heading levels.

### `features`

Sharing and subscript are opt-in. The other features default to enabled.
With `features.subscript` enabled, `H~2~O` renders as `H<sub>2</sub>O`.
Otherwise single tildes keep their strikethrough meaning. Double tildes
always mean strikethrough. Both renderers accept `x^2^` for superscript
and `==text==` for highlighting.
The JSON renderer still escapes author-supplied HTML.

With `features.wikilinks` enabled, `[[note#Heading|label]]` and `[[#Heading]]`
resolve against rendered heading text or IDs, including when the TOC is
hidden. Exact page names containing a hash take precedence. Cross-page links
include the site base path and an escaped fragment. Previews, backlinks and
graph edges use the page URL without the fragment. Same-page jumps create
no edge or backlink. Missing headings follow the usual broken-link behavior
and produce a warning and plain display text in the JSON renderer.

`search-index.json` is emitted regardless of the
`search` toggle (it also powers hover link previews); `search` only controls
the search UI.

### `navigation`

```json
{ "mode": "automatic", "includeTags": false }
// or
{ "mode": "explicit", "items": [{ "label": "Home", "path": "/" }] }
```

- `mode` (default `automatic`) chooses how the nav bar is built:
  - `automatic` derives nav from the garden's public top level (root notes and
    section homes). `includeTags` appends a Tags item when tagged pages produce
    a Tags index.
  - `explicit` uses `items` verbatim; `includeTags` is ignored (add `/tags/`
    yourself).
- The mode is chosen by the `mode` value alone. The presence of any other
  field never changes the mode.
- Automatic navigation is generated by shared core code, so the CLI and
  renderer produce identical navigation from identical config.


#### Everything and responsive sections

Set `navigation.everything` to `true` (default `false`) to add an **Everything ▾**
section picker. Its first link opens `/everything/`; all configured navigation
items remain available below it. Shortcut links appear beside the picker when
there is room. The browser measures actual widths and refits after resizing or
font loading; link counts are not fixed at build time. Enabled feed, graph,
search, and theme controls sit on the right behind a separator. At small phone
widths, search stays visible and the remaining tools use the Site menu.

```json
{
  "navigation": {
    "mode": "automatic",
    "everything": true,
    "everythingExclude": ["/about/", "/now/"]
  }
}
```

The Everything index lists published non-index pages across all sections,
newest `date` first (undated entries last, ties ordered by slug). Home and section
indexes are omitted. The CLI's `--drafts` preview includes drafts as elsewhere;
hosted callers supply the published page set. `everythingExclude` defaults to
an empty list and accepts site-relative page or section paths, matching exact
paths and their descendants. Exclusions only remove entries from this index;
they do not make content private or remove it from search, feeds, or navigation.
Use exclusions for utility pages such as About; Leafpress does not infer them
from titles. `/everything/` and its subtree are reserved while enabled, and
conflicting content causes an error. Existing home pages remain unchanged.

The renderer returns the generated index in `sections` with slug `everything`,
using the same output shape as other generated sections.

The picker uses a native disclosure with ordinary links, including without
JavaScript. Escape closes it and restores focus; clicking or tabbing outside
closes it. The current destination is highlighted in the menu and shortcuts.

### Bottom navigation

Set `theme.navStyle` to `"bottom"` for a scroll-aware bottom dock. It works with
both existing navigation and the Everything section picker:

```json
{
  "theme": { "navStyle": "bottom" },
  "navigation": { "everything": true }
}
```

The dock begins with a fixed Home icon on desktop and mobile,
including without JavaScript. Its accessible label and tooltip retain the full
site name. A divider separates Home from the adjacent section links, matching
the utility divider on the right. On pointer-driven desktops the dock hugs its visible contents and uses 12px
visible gaps between icons, dividers, and outer edges, with compact 32px icon
targets. Mobile and touch layouts retain 44px targets. There is no separate top masthead in bottom mode, so the
page title leads the content. Header navigation is unchanged. The dock holds
section navigation and reader tools, with menus opening upward. Its surface and corners follow the
selected preset: rounded Classic/Aurora, restrained Quiet, and squared
Paper/Terminal. Light and dark modes use the preset's existing colors.

The dock honors all three `navActiveStyle` values. Underlines stay inside the
link bounds so scrolling cannot clip them; Aurora retains its gradient underline.
Quiet adds font weight to the base active style to distinguish its neutral colors.

The dock hides after 120px of downward scrolling and returns after 120px upward.
Changing direction resets this distance. It stays visible at the top and bottom
of the page, while menus are open, or while a dock control has keyboard focus.
Tab reveals it before moving focus. The slide respects reduced-motion settings;
without JavaScript the dock remains visible.

The dock respects the device's bottom safe area and reserves space beneath the
footer. Its measured height updates on resize/font loading, keeping the last
content reachable without treating the dock as a top header for anchor links.
Without JavaScript, ordinary links and the native Everything picker still work.
When Everything is disabled, long legacy section lists scroll horizontally.

### `build`

The CLI honors `build`; the renderer accepts and validates it for shape parity
but performs no I/O. The `deploy` object that earlier versions accepted is
rejected by both interfaces with an error explaining how to remove it.

## Renderer input

The full object read from stdin:

```json
{
  "contractVersion": 2,
  "config": { "…the configuration schema above…" },
  "render": {
    "slug": "hosted-garden",
    "footerAttribution": { "name": "Acme", "url": "https://acme.example" }
  },
  "content": {
    "pages": [],
    "styleCSS": "",
    "assets": []
  },
  "options": {
    "emitAssets": false
  }
}
```

- `config` is the shared configuration schema. Omit it entirely for the default
  site.
- `render` holds the only genuinely host-only concerns:
  - `slug` is the hosted garden's identity/routing key. It has no natural
    default; if omitted it defaults to `"garden"` and the renderer emits a
    warning, so a render never fails on it but the omission is visible. Hosts
    should always supply it.
  - `footerAttribution` is renderer-only white-label branding. Its required
    `name` renders after "Grown with"; its optional `url` must be an absolute
    HTTP(S) URL. Omitting the block yields the default "Grown with leafpress"
    footer. It is structured, never raw HTML or script.
  - `generatorCredit` is an optional boolean. Omitted or `true` keeps the
    existing credit; `false` removes the entire "Grown with …" line.
    `false` together with `footerAttribution` is an input error.
  - `copyrightFallback` accepts only `""` (default, no fallback) or
    `"title"`. Any other value is an input error. With `"title"`, when both
    `site.footer` and `site.author` are unset and `site.title` is non-empty,
    the copyright line is `© {title}. All rights reserved.`
  - These host controls, including `footerAttribution`, appear only inside
    `render`, never in `leafpress.json`. The copyright and credit lines are
    independent; the CLI retains its default generator credit and has no title
    fallback. All additions are optional and contractVersion remains 2.
- `content` carries the in-memory equivalents of the filesystem inputs a CLI
  build reads:
  - `pages` (default `[]`) — the published pages (schema below).
  - `styleCSS` (default `""`) — the in-memory `style.css`, appended after the
    shared base, selected bundled theme, and self-hosted fonts using the same
    CLI composition. Trusted owner configuration.
  - `assets` (default `[]`) — declares the user assets the caller will serve
    alongside the site (custom fonts and uploaded favicon/social images under `static/`). Each entry
    carries `logicalPath`, `contentType`, `sha256`, `size`, and an optional
    site-relative `outputPath`, validated with the shared manifest rules.
    Entries in the reserved `static/leafpress/` namespace are rejected. An
    explicit `outputPath` is restricted to exactly a built-in's output path
    (the three root favicons); ordinary assets, custom fonts included, leave it
    empty and serve at their logical path, so a caller entry can never claim a
    generated file's location (`style.css`, `index.html`, `404.html`, feeds).
    A caller favicon replaces the bundled manifest entry. Custom fonts
    referenced by the config but not declared here produce a warning: the site
    will 404 them unless the host serves them another way.
- `options.emitAssets` (default `false`) requests base64 artifacts carrying the
  bytes of the built-in manifest entries. Leave it off for routine renders: the
  asset manifest is always present, and synchronization is hash-driven (below).

### Page schema

Each entry in `content.pages`:

```json
{
  "slug": "essays/my-post",
  "title": "My Post",
  "markdown": "…",
  "tags": ["notes"],
  "createdAt": "2026-01-01T00:00:00Z",
  "updatedAt": "2026-01-02T00:00:00Z",
  "description": "",
  "growth": "seedling",
  "image": "",
  "toc": null,
  "readingTime": null,
  "isIndex": false,
  "sort": "date",
  "showList": null
}
```

- `slug` is required for ordinary pages and may carry path segments; section
  membership derives from the slug's directory, exactly like the CLI build.
  Slugs share the CLI path validator: whitespace, control characters, URL
  delimiters (`#`, `?`, `%`, `&`), quotes, filesystem-unsafe punctuation, empty
  or dot segments, trailing dots, and Windows device names are rejected. Unicode
  letters are supported. Output route collisions are checked case-insensitively
  for portability across hosting and development filesystems.
- `isIndex` marks a section home (the CLI's `_index.md`): `slug` is the section
  path, `markdown` becomes the intro above the child listing. An `isIndex` page
  with slug `""` is the garden home. `sort` (`date` | `title` | `growth`) and
  `showList` mirror the `_index.md` frontmatter keys.
  Every required ancestor section is generated, including ancestors of empty
  explicit indexes. Home and automatic navigation list only root notes and
  top-level folders; each section lists immediate child folders and direct notes.
  Explicit indexes retain their title, intro, sort and showList at any depth.
  They show backlinks and identify the current graph node. Links to authored
  indexes use inline preview metadata and do not add them to search results.
  Generated sections are returned in `sections`; explicit non-root indexes stay
  in `pages`. Note permalinks do not change. All required ancestor routes take
  part in collision validation. Section feeds include descendant notes, sitemap
  includes generated sections, and synthetic entries never enter authored-note
  search, graph, backlink or feed-item collections.
- `title` defaults to the slug; `growth` must be one of
  `seedling` | `budding` | `evergreen`; `readingTime`, when set, overrides the
  computed value and must be positive; timestamps are RFC3339.
- Page `image` accepts a local path or an absolute HTTP or HTTPS URL without
  user information. A configured base URL prefixes local paths only. URLs
  beginning with `//` and other schemes are rejected. When the field is empty
  the site default applies. For local filenames containing a colon, start
  the path with `/`. Encode a literal `%` as `%25`.
- `tags` supplies explicit page metadata. Inline tags found in `markdown`
  (for example, `#notes`) are merged into that list. Tag URLs and grouping
  use lowercase NFC, so canonically equivalent spellings share one page
  and feed. The explicit tag's order and spelling win in page metadata.
  Both forms accept Unicode letters and numbers with attached combining
  marks, hyphens and underscores.

## Invariants

- **One schema.** `leafpress.json` and the renderer's `config` are the same
  object with the same defaults and the same validation. No dual mode, no
  fallback branch.
- **Everything has a default.** Any config field may be omitted; omission
  yields the documented default and never changes behavior relative to another
  field being present. `render.slug` is the sole exception (host identity), and
  even it defaults with a warning rather than failing.
- **One URL, one meaning.** `site.baseURL` is the canonical absolute URL; the
  internal base path is derived from it. There is no second URL field.
- **Explicit navigation mode.** Nav is `automatic` or `explicit` by the `mode`
  value alone.
- **No silent loss.** Conflicting or unknown fields are rejected, not ignored.
  Input must contain exactly one JSON value; trailing JSON or garbage is invalid.
- **Safe paths.** Every slug and output path is rejected if it contains unsafe
  characters or dot segments.
- **Known origin for absolute URLs.** When `site.baseURL` is empty, artifacts
  that require an absolute origin (sitemap `<loc>`, the robots `Sitemap:`
  directive, RSS links) are skipped with a warning rather than emitted with
  invalid relative values.

## Output

The top-level output object:

```json
{
  "pages": [{ "slug": "…", "html": "…" }],
  "index": "…",
  "sections": [{ "slug": "…", "html": "…" }],
  "tags": { "index": "…", "pages": [{ "tag": "…", "html": "…" }] },
  "css": "…",
  "assetManifest": [ "…" ],
  "assetRegistryId": "…",
  "artifacts": [ "…" ],
  "warnings": [ "…" ]
}
```

### Artifacts

Generated site files, each using the exact CLI filename:

- `static/leafpress/app.<sha256-prefix>.js` always; every rendered HTML
  document references this one site-wide client bundle from its `<head>`. The
  32-hex-character prefix is the first 128 bits of the bundle's SHA-256 and
  changes when feature or base-path configuration changes.
- `graph.json` when the graph feature is enabled
- `search-index.json` always (full-text search and hover link previews share
  it). The `search` feature only toggles the search UI. Gardens without
  searchable notes produce an empty JSON array (`[]`).
- `feed.xml` when RSS is enabled, plus `<section>/feed.xml` for every
  section and `tags/<tag>/feed.xml` for every tag
- `robots.txt`
- `sitemap.xml`
- `404.html`

Each artifact has `path`, `content`, `contentType`, and `encoding`. The
`encoding` field is present on every artifact and is authoritative — hosts must
never sniff. Generated site artifacts are always `utf8`. Asset artifacts — one
per built-in manifest entry, appearing only when `options.emitAssets` is set —
are always `base64`, regardless of MIME type (the OFL license texts are base64
too).

The generated client bundle is an artifact, not an `assetManifest` entry. Its
bytes depend on the current render configuration and are returned on every
render so a host can publish the exact content-addressed path referenced by the
HTML. Hosts should replace the publication snapshot atomically so superseded
bundle hashes do not accumulate.

### Asset manifest

`assetManifest` is the combined manifest of every asset the rendered site
requires: the referenced built-ins (favicons, the bundled font faces and OFL
license texts of configured families) plus every caller-declared asset, with
caller entries replacing built-ins on output-path collision. Each entry is
metadata only: logical path, content type, lowercase-hex SHA-256, size, and the
site-relative output path when it differs from the logical path. Hosts
materialize each entry through their own storage and serve it at its output
path inside the garden's route.

When `site.favicon` is set, the root favicon built-ins are omitted from the
required set, the merged manifest, and `emitAssets` bytes (caller-declared
entries are still retained). Declare the uploaded file normally with a
`static/uploads/...` logical path and no `outputPath`. For example,
`site.favicon: "/static/uploads/icon.png"` references the asset with
`logicalPath: "static/uploads/icon.png"`. The host serves the original bytes.
The same applies to `site.image`. A configured favicon or site image under
`/static/` whose served path is absent from the merged manifest produces a
warning, not an error. Paths outside `/static/` are accepted by the renderer
without manifest warnings; the host is responsible for serving them. The CLI
requires custom favicons under `/static/`, which its normal static copy step
materializes.

**Synchronization is hash-driven, per entry.** The manifest lists only what the
current configuration references, so no single identifier can stand in for "I
have everything this render needs" — a theme change can require built-ins an
earlier render never mentioned. For each entry: if content with that `sha256`
is not already stored, bytes are needed (re-render with `options.emitAssets`
for built-ins; caller assets are the caller's own files). `assetRegistryId` is
the content-derived identity of the full built-in set — useful for
observability and prefetching, but it is **not** a valid skip signal on its own
(see docs/07_ASSET_ARCHITECTURE.md).

When `options.emitAssets` is set, each *built-in* manifest entry also appears in
`artifacts` with `encoding: "base64"`, at its **effective output path** — the
exact filename a CLI export serves (`favicon.ico`, not its registry logical
path) — so a host that stores artifacts by `path` puts every file where the
site links expect it. Overridden built-ins and caller assets are never emitted:
the renderer does not have their bytes.

## Trust boundary

`site.headExtra` and `content.styleCSS` are trusted owner configuration, just
as they are in a local leafpress project, and are emitted without escaping.
Applications should not expose them to untrusted garden readers or
collaborators without an explicit trust decision. Everything else that reaches
template output — titles, descriptions, author, nav labels, theme values, tags,
and footer attribution — is escaped or validated at the input boundary. Raw
HTML in author markdown renders as visibly escaped text, because this bridge
serves multi-tenant user content to third parties.

## Purity

The renderer is a pure transform: no filesystem, network, database, or
deployment access. Asset bytes it emits come exclusively from its own embedded
registry; it never receives storage credentials.

Exit codes: `0` success (warnings allowed), `1` invalid input, `2` internal
render failure. Only JSON is ever written to stdout.

The CLI applies `build.publish` before rendering: `explicit` requires per-note
`publish: true`, including authored indexes. `publish: false` is always excluded;
`--drafts` only overrides `draft`, never publication permission. The renderer
validates the setting but receives an already-selected page set.
