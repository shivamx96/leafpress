---
title: "Changelog"
date: 2026-01-06
toc: false
---

## Unreleased

- Inline code now has the same background and padding in headings and tables as in paragraphs. Code blocks inside lists keep their block styling.
- Use the keyboard to explore graph connections, open notes and read growth stage descriptions.
- Highlighted graph connections now follow the accent color in every theme, including when you switch between light and dark mode.
- Adding or restoring a note in preview now keeps navigation, backlinks, graph data and tied search results in the same order as a clean build.
- Live preview now refreshes automatic navigation on the tag index and every tag page when you rename a section or add, rename or remove a top-level note.

## v1.1.8
*December 28, 2026*

**Check your published site for notes you meant to exclude.** Earlier versions could overlook `draft` or `publish` when the frontmatter delimiters had trailing spaces or tabs. Leafpress now honors those flags. If you find an unintended note, check its [frontmatter](/guide/writing/#frontmatter), then rebuild and redeploy.

- If blank lines precede frontmatter containing publication flags, Leafpress reports the file and line. Move the opening `---` to the first line.
- **Check [frontmatter dates](/guide/writing/#obsidian-compatible-aliases) before upgrading.**
  Invalid non-empty dates and aliases now stop builds and preview, even
  without `--strict` and in notes excluded from publication. Previously,
  Leafpress could substitute the file modification time or drop the date.
  Correct the field named in the error or remove it to use the default.
  Markdown now accepts minute-precision times such as `2026-01-15 10:30`.
- Set `readingTime` to a positive whole number of minutes or omit it for automatic calculation. For section listings, use `date`, `title` or `growth` for `sort`. Invalid values stop the build.
- Canonical and social links work with or without a trailing slash in `site.baseURL`. Page images can use a local path or a full HTTP or HTTPS URL.
- Everything omits the home page whether you use `index.md` or `_index.md`. Authored section pages now have [link previews, backlinks and a highlighted graph node](/guide/wiki-links/).
- The graph skips self-links. Disabling wiki-links removes their graph connections and backlinks. You can still hide backlinks alone and keep the graph.
- Search and excerpts keep words intact across inline formatting and omit footnote numbers and return arrows. Mermaid source stays out of search, excerpts and reading time. Gardens without searchable notes now produce an empty array in `search-index.json`.
- Adjacent [callouts](/guide/writing/#callouts) keep their own code spans. Wiki-links and tags in titles stay literal. Put them in the body to create links and tags.
- Standalone [YouTube URLs](/guide/writing/#youtube-embeds) preserve start times. Labeled YouTube links stay links. External Markdown links with formatted labels now open in a new tab and show an arrow.
- The Copy button now works on plain code blocks and fences with an unrecognized language.

## v1.1.7
*December 27, 2026*

**Leafpress now protects notes in generated folders and handles more Unicode spellings.** If a build stops because it found a Markdown note in your output directory, move the note to a source folder and rebuild. Files under `static/` are still copied verbatim, including drafts.

- [`leafpress new`](/guide/cli/) refuses to create notes in `static/` or in current or previous output directories. Builds stop before overwriting Markdown outside the output directory’s copied `static/` tree.
- Builds and live preview skip generated sites when scanning for notes, so old copies of downloads stay out of search and feeds. If a previous output directory contains a possible note, Leafpress warns you and strict builds stop. [Output directory guide](/guide/configuration/).
- You can initialize, build and preview a garden through a symbolic link or Windows directory junction.
- Builds and the JSON renderer reject two pages whose URLs differ only in how Unicode characters are encoded. Unique page URLs keep their original spelling.
- `leafpress new` preserves combining marks in filenames and titles, including words such as `हिन्दी`. [Wiki links](/guide/wiki-links/) recognize equivalent spellings in paths, filenames and titles.
- Tags retain combining marks. Equivalent spellings of `#café` share a tag page and feed. The unaccented `#cafe` stays separate.
- Heading links have accessible names. Tab reveals heading links and code Copy buttons. Tab and Shift+Tab stay inside search and graph dialogs. Closing a dialog returns focus to the original control or its menu button.
- Wide tables in Classic scroll horizontally within the article on narrow screens.

## v1.1.6
*December 27, 2026*

**Local preview now follows your publishing settings when you change configuration.** Previously, editing the default configuration or switching output directories could leave unmarked notes visible in preview even when the selected configuration required explicit publishing.

- `leafpress serve --config` watches the selected file, including files outside the garden. If a reload fails, the last successful preview stays available.
- Preview switches to a new `build.outputDir` after a successful rebuild. Changing `build.ignore` also updates which folders preview watches for edits.
- Preview serves pages and assets under the path in `site.baseURL`, such as `/repo/`, and opens dotted slugs such as `/v1.0/`. [Preview guide](/guide/cli/).
- `leafpress serve --verbose` shows the source note and missing wiki-link target when you edit a note or delete a linked page.
- Media embeds stay literal in code examples. Filenames containing spaces, `#`, `?` or `%` now produce correctly escaped media URLs.
- Images and text wrapped in a Markdown link keep the destination you chose.
- A folder named `index` gets its own section at `/index/`, separate from the home page. You can also set a frontmatter `slug` for filenames with no URL-safe characters, such as `⭐.md`. [Writing guide](/guide/writing/).

## v1.1.5
*December 27, 2026*

**Publishing fix.** Leafpress now honors `draft` and `publish` in Markdown files that start with a UTF-8 byte-order mark. If you use these files, check your published site for notes you meant to exclude, then rebuild and redeploy with v1.1.5.

- With Everything enabled, builds now reject case variants of its reserved route so the listing cannot overwrite a note or section.
- The graph opens in new gardens with no wiki-links. Search runs the latest query as soon as the index loads and retries failed requests when reopened.
- Quoted lists keep their structure. Inline code in hosted callout titles no longer displays placeholder text.
- Heading links now handle non-Latin text and repeated headings, and remain available when the table of contents is hidden.
- Renaming a note during local preview removes its old URL and search entry.
- Pages only advertise RSS feeds that the build generates.
- CI and release builds now use Go 1.27.5 to address [GO-2026-7038](https://pkg.go.dev/vuln/GO-2026-7038). The website and benchmark builds use the same patch. The minimum Go version for source installs and Core consumers remains 1.26.

## v1.1.4
*November 26, 2026*

- Updated WebSocket dependencies to address GO-2026-6278.
- Fixed the starter garden so fresh sites pass strict builds.
- Added a CLI reference and corrected installation, configuration, and deployment docs.

## v1.1.3
*November 20, 2026*

- **Nested sections:** The CLI and renderer now preserve the full folder hierarchy, generating missing ancestor section homes and listing immediate child folders alongside direct notes. Existing note URLs stay unchanged. Required ancestor routes participate in collision validation; a note such as `clients.md` cannot share a route with the section for `clients/acme/plan.md`. [Docs](/guide/writing/).
- **Wiki-links in tables:** Escaped pipe aliases now resolve consistently in rendered links, backlinks, and the graph. [Docs](/guide/wiki-links/).
- **Security:** Release binaries and CI now use Go 1.27.4 to fix the HTTP/1 server crash advisory [GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859). The minimum Go for source installs and Core consumers remains 1.26.

## v1.1.2
*November 9, 2026*

- **Opt-in publishing:** Set `build.publish` to `"explicit"` to publish only notes marked `publish: true`. [Docs](/guide/configuration/#opt-in-publishing).
- **Security:** Root `favicon.ico`, `favicon.svg`, `favicon-96x96.png` and `style.css` overrides that are symlinks pointing outside the project are now refused, as content and `static/` files already were. Before this, their targets were published. [Docs](/guide/theming/#custom-css).
- **Safer `--config`:** A `--config` path that does not exist is now an error. Before this, `build` and `serve` silently used default settings, ignoring `build.ignore`. [Docs](/guide/configuration/).
- An unreadable `style.css` now fails the build instead of publishing the site without custom styles.

## v1.1.1
*October 27, 2026*

- **Footer controls:** Custom footer text and host-controlled generator credit. [Docs](/guide/configuration/#footer).
- **Everything navigation:** An all-pages index with responsive section shortcuts. [Docs](/guide/configuration/#everything-and-responsive-sections).
- **Bottom dock:** Theme-aware navigation that hides while scrolling down and returns on scrolling up. [Docs](/guide/theming/#bottom-navigation).
- **Theme controls:** Compact menus show the current Auto, Dark, or Light mode. [Docs](/guide/theming/#light-and-dark-mode).
- **Active-link fixes:** Correct dock underlines and a clearer active state in Quiet. [Docs](/guide/theming/#bottom-navigation).

## Core v1.1.0
*October 27, 2026*

- Published the `core/v1.1.0` Go module with the footer, Everything navigation,
  bottom dock, and theme-control changes listed under v1.1.1 above.
- This was a Core-only tag; there was no CLI or binary v1.1.0 release. The
  v1.1.1 release shipped those features to CLI users and corrected the CLI's
  checksum for the published Core module, including its license.

## v1.0.0
*October 26, 2026*

- **First stable release of leafpress.** Turn Markdown into a static digital garden with wiki-links, backlinks, search, a graph view, RSS feeds, and five bundled themes with light and dark appearances.
- Includes the standalone CLI, the Core Go library, and the `leafpress-render` bridge for hosted integrations. See the [installation guide](/guide/installation/) to get started.
- Promotes v1.0.0-rc.3 without application code changes. Existing RC.3 sites require no configuration or content migration.
- Release binaries and CI now use Go 1.27.3 to fix certificate-validation advisory GO-2026-6809. The minimum Go for source installs and Core consumers remains 1.26.

## v1.0.0-rc.3
*October 12, 2026*

- Release binaries and CI now use Go 1.27.2, which clears the standard-library advisories GO-2026-6604 through GO-2026-6617 reported against Go 1.27.1. The minimum Go for `go install` and Core consumers stays at 1.26.
- Mermaid diagrams now match the active theme. Each bundled theme supplies its own diagram fonts and colors through `--lp-diagram-*` CSS properties, dark mode renders diagrams again instead of inverting them, node corners follow the theme's radius, and custom CSS can override the palette. [Details](/guide/theming/#diagram-colors).
- The theme toggle now switches appearance on every click. Selecting the system's current appearance restores automatic switching; explicit overrides persist across visits and system appearance changes. [Details](/guide/theming/#light-and-dark-mode).

## v1.0.0-rc.2
*October 8, 2026*

- Added the minimal `quiet` theme with light and dark appearances.
- Set `site.favicon` to use one raster image as your browser and Apple touch icon. [Details](/guide/theming/#custom-favicon).
- Added RSS feeds for each section and tag.
- Content images now open full size in a new tab.
- Fixed social-preview images and Twitter cards, including on tag pages.
- Fixed mobile menus appearing behind page content.
- Builds now report clear errors when page URLs collide with generated files.
- `site.image` now rejects absolute URLs, parent traversal, queries, and fragments; use a site-relative path instead. Hosted rendering also warns about undeclared favicon and site-image assets. [Details](/guide/configuration/#favicons-and-social-images).

## v1.0.0-rc.1
*October 3, 2026*

- **Navigation items can link outside the garden.** In explicit navigation mode, a `path` may be an absolute `http://` or `https://` URL as well as a site-relative path. External items are rendered verbatim, open in a new tab with `rel="noopener"`, never show as the active link, and carry the `lp-nav-link--external` class. Other schemes are still rejected. See [Configuration](/guide/configuration/#navigation).

## v1.0.0-beta.22
*September 30, 2026*

- **Any Google Fonts family works by name, self-hosted.** Set `fontHeading`, `fontBody`, or `fontMono` to a family such as `"Playfair Display"`, and the first `leafpress build` or `serve` downloads it into `static/fonts/` with its license, recorded with checksums in `static/fonts/fonts.lock.json`. Later builds are offline and reproducible, and readers never load fonts from Google. Misspelled names suggest the closest family. `--strict` builds never download, and `--offline` or `LEAFPRESS_OFFLINE=1` turns downloads off. See [Theming](/guide/theming/).
- `theme.fonts` entries accept an optional `unicodeRange`, so a family split into subset files can be declared.
- The Terminal theme now honors heading and body font overrides in titles, navigation, page text, search results, and link previews.
- **Breaking: `theme.remoteFonts` is removed.** Pages no longer link Google Fonts at read time. A config that still sets `remoteFonts` fails to load with an error saying to delete it; the next build downloads the same families and self-hosts them. The Go field `config.Theme.RemoteFonts` is removed.
- **leafpress bundles only the seven fonts its themes use** (Bricolage Grotesque, Space Grotesk, Newsreader, Inter, Source Serif 4, JetBrains Mono, and IBM Plex Mono), about 1.2 MB less per binary. Atkinson Hyperlegible Mono and Next, Crimson Pro, Fira Code, Fraunces, Geist, Geist Mono, IBM Plex Sans, Lora, and Source Code Pro still work by name: the first CLI build downloads them from Google Fonts and self-hosts them.
- **Breaking for renderer hosts:** `leafpress-render` no longer bundles those ten families. It warns and falls back to system fonts for them, and `assetManifest` and `emitAssets` no longer include their files. Declare them under `theme.fonts` and supply the files as assets to keep them.
- **Breaking: the `deploy` block is rejected.** `leafpress deploy` was removed in beta.20, but configs created by earlier `leafpress init` runs still contain an empty `"deploy"` block. Builds and `leafpress-render` now stop with an error that says to delete it; remove the block from `leafpress.json` to upgrade. The Go types `config.DeployConfig` and `Config.Deploy` are removed.
- **Breaking for Go library users:** `templates.BaseCSS`, `templates.ClassicCSS`, and `templates.DefaultCSS` are removed. Use `themes.BaseCSS` for the shared layer and `templates.CSSForPreset` for a complete theme stylesheet.
- `leafpress init` writes a tidier project: `leafpress.json` has no `deploy` block or `null` values and ends with a newline, the sample `index.md` is dated the day it was created instead of a fixed 2025 date, the `style.css` comment lists the CSS variables themes actually define, and re-running `init` no longer appends a duplicate `_site/` line to `.gitignore`.
- Stopping `leafpress serve` with Ctrl+C exits cleanly instead of reporting `Error: http: Server closed` and a non-zero exit status.
- Command failures such as a config error or a strict-build warning print only the error, not the command's full usage text. Mistyped flags and arguments still show usage.
- Installing from source with `go install`, or using Core as a library, now requires Go 1.26 or newer; Go 1.25 no longer receives security fixes. Release binaries are built with Go 1.27.1. The Go dependency updates `golang.org/x/mod` v0.41.0, `golang.org/x/text` v0.42.0, and `golang.org/x/sys` v0.48.0 clear advisories GO-2026-6179, GO-2026-6180, and GO-2026-5024, none of which leafpress's code called.

## v1.0.0-beta.21
*September 25, 2026*

- **Breaking: page URLs are cleaned from filenames.** Spaces and punctuation in file and folder names become hyphens, while letter case and Unicode are kept: `My Note.md` publishes at `/My-Note/`, `Q&A.md` at `/Q-A/`, and `Field Notes/` at `/Field-Notes/`. Filenames that were already URL-safe keep their URLs. Update external links to affected pages, or set the new `slug` frontmatter field to choose a page's URL name. Wiki-links still resolve by the original filename, and titles, section titles, and navigation labels keep the original punctuation.
- **Breaking: builds reject routes that are not portable.** Windows device names such as `CON`, URLs that differ only in letter case (`Notes.md` beside a `notes/` folder), and files or folders whose names clean to the same URL (`My Note.md` and `My-Note.md`) stop the build and name what collided.
- **Breaking for renderer hosts: stricter input.** `leafpress-render` applies the same route validation to host-supplied slugs and rejects whitespace, URL delimiters (`#`, `?`, `%`, `&`), quotes, filesystem-unsafe punctuation, Windows device names, and case-only collisions. Renderer input and `leafpress.json` must contain exactly one JSON value; trailing content is rejected.
- Added `leafpress build --strict`, which prints warnings such as broken wiki-links and fails before replacing the last successful output. Config and frontmatter errors now name their source file.
- A home page without a frontmatter `title` uses the site title in its heading, page metadata, search index, and graph instead of showing `.`, matching the embedded renderer.
- Preview rebuilds title generated sections the same way as full builds; `field-notes/` no longer becomes "Field-Notes" after an edit.
- `leafpress new` rejects absolute and parent-traversing input paths, including Windows drive paths that previously became unintended local filenames.
- Updated `golang.org/x/text` to v0.39.0 in Core and the CLI to fix [GO-2026-5970](https://pkg.go.dev/vuln/GO-2026-5970), an infinite loop on invalid UTF-8 input that can affect automatic navigation and section index titles.
- Release builds use the same patched Go toolchain as CI, require the release commit to pass the test suite, and scan every platform binary for known vulnerabilities before publishing. CI checks both Go modules for reachable vulnerabilities, runs native installation, build, update, and preview checks on macOS and Windows, and runs Firefox and WebKit reader checks alongside full Chromium conformance. Dependabot proposes Go and GitHub Actions updates weekly.
- The documentation website revalidates mutable assets such as styles and Mermaid after deployments; one-year immutable caching applies only to the content-hashed client bundle. Custom hosting guidance explains the same policy.

## v1.0.0-beta.20
*September 3, 2026*

- **Breaking: removed `leafpress deploy` and its built-in provider authentication.** Build with leafpress, then publish `_site/` with the hosting provider's supported CLI or CI integration. Existing `deploy` configuration remains accepted but is ignored so gardens can migrate without a config parsing failure.
- **Breaking: removed `leafpress status` and its local deployment manifest.** Provider-native dashboards and CLIs are now the source of truth for deployment state.
- Added `theme.listColumns` to select one, two, or three columns for section and tag-page lists on desktop; mobile layouts remain single-column.
- Fixed Aurora and Paper page titles wrapping earlier than their containers required.

## v1.0.0-beta.19
*August 20, 2026*

- **`leafpress serve` now binds 127.0.0.1.** The dev server has no authentication and can publish drafts, so it no longer listens on every interface. Preview from another device with `leafpress serve --host 0.0.0.0`, which says so explicitly; the startup URL follows the bind address.
- **`build.ignore` honors the documented glob patterns.** `drafts/**`, `*.draft.md`, `notes/*.wip.md`, and `a/**/tmp.md` now match — previously every documented example silently matched nothing — and a malformed pattern is a config error instead of a no-op. Note the widening: a bare name such as `drafts` hides that folder at any depth, per the gitignore convention. `docs/` is no longer reserved, so a garden can publish its own documentation; hide it with `build.ignore` if you would rather not.
- **Content that points outside the garden is refused.** Symlinks under content or `static/` that resolve outside the project are rejected on scan, single-file parse, and static copy; `leafpress new` writes through `os.Root` so existing links cannot redirect it; and tag names that would escape the generated tags directory are rejected.
- **Site and page metadata is escaped in CLI builds.** A double quote in a description closed the `content="..."` attribute early and truncated `og:description`. The CLI and the hosted renderer now share one set of escaping helpers, and wikilinks resolve from both the raw and escaped spelling of a title, so `[[Q&A]]` still works. Goldmark 1.8.5 also strips entity-encoded `javascript:` autolinks.
- **Wikilinks are parsed as Markdown syntax nodes.** Links inside code spans and blocks, escapes, raw HTML attributes and comments, Obsidian embeds, and ordinary Markdown link labels no longer create backlinks or graph edges, and labels and hrefs are escaped on output.
- **The graph opens without monopolizing the page.** Layout runs in 10 ms animation-frame slices, repulsion uses a spatial hash instead of all-pairs comparison, adjacency and tag data are pre-indexed, labels are built once, and `prefers-reduced-motion` does less work.
- Mermaid is vendored at 11.16.1 with refreshed SHA-256 pins, and the hardening keys are locked so a diagram's own `%%{init: ...}%%` directive cannot re-enable `securityLevel: loose` or HTML labels. With HTML labels off, `$$...$$` math stays literal text.
- `--config`/`-c` is honored by `deploy`, `status`, and `init`, which previously read or wrote `leafpress.json` regardless of the flag.
- The serve watcher shares one exclusion predicate with the content scan, so reserved names and `build.ignore` can no longer disagree about what is content, and incremental rebuilds refresh navigation, wikilink aliases, backlinks, tag listings, RSS, sitemap, and graph/search data.
- Conflicting output routes are rejected before a build instead of quietly overwriting, and ordinary files such as `migration_index.md` keep their own route.
- Frontmatter values and Markdown body lines longer than 64 KiB are preserved instead of being truncated.
- Documentation corrections: the GitHub Actions deploy example needs `permissions: contents: write` and a non-reserved secret name; the theming link scaffolded into `style.css` points at `/guide/theming/`; the deploy providers are exactly GitHub Pages, Vercel, and Netlify, with `leafpress build` as the escape hatch for any other host; and the Obsidian plugin is marked as not yet available.

## v1.0.0-beta.18
*August 13, 2026*

- **Added four bundled visual themes.** Select `classic`, `aurora`, `paper`, or `terminal` with `theme.preset`. Classic remains the default for existing gardens, while explicit font, accent, background, and navigation settings continue to override preset defaults.
- **Added automatic inline tags.** Tags written as `#notes` in ordinary Markdown now become links and feed tag pages, navigation, graph/search metadata, and incremental rebuilds alongside frontmatter tags. Code, links, URLs, raw HTML tags, escaped hashes, and unsupported nested tags remain literal.
- Color schemes now apply before styles load and stay synchronized with saved or operating-system preferences.
- Added a representative theme garden and a 148-case browser conformance suite covering every preset, navigation and active-link style, desktop and mobile layouts, light and dark appearances, and reader tools including search and graph.

## v1.0.0-beta.17
*August 11, 2026*

- **Reduced repeated JavaScript in generated sites.** leafpress now emits one content-addressed client bundle shared by every page instead of embedding the same client code into every HTML document. Bundle paths change with relevant configuration, stale hashes disappear on full rebuilds, and native CLI and hosted-renderer output remain in parity.
- **Preloaded selected self-hosted fonts.** Pages preload one normal face for each configured heading, body, and monospace family in role order, while deduplicating reused families and leaving italic and extended-Latin faces demand-loaded.
- **Made full builds transactional and output cleanup safer.** Builds render into staging and replace the published site only after every artifact succeeds; failures preserve the previous output. Output directories must remain inside the project, symlink escapes are blocked, and non-empty custom directories require leafpress ownership before cleanup.
- Section index introductions now use the same rich-content styling as ordinary pages.
- Rebuilt the SSG benchmark around a deterministic notes/posts/tags workload, normalized routes and support pages across generators, rotated run order, logical output sizes, strict output contracts, pinned Docker inputs, and independently visible standalone CLI validation.

## v1.0.0-beta.16
*August 3, 2026*

- **Hardened the multi-tenant renderer against stored XSS.** TOC headings are escaped, search results are built without unsafe `innerHTML`, theme backgrounds are validated end to end, renderer failures stay inside the escaping boundary, and sitemap/RSS URLs are XML-escaped.
- **Secured `leafpress update`.** Release downloads are verified against `checksums.txt`, replacement uses a same-directory atomic rename, and accidental downgrades are rejected.
- Fixed graph edges disappearing when backlinks were disabled, deduplicated repeated wikilinks, normalized case-variant tags, made RSS ordering deterministic, and made title/description truncation Unicode-safe.
- Reworked incremental serving so rebuilds are serialized, bulk file changes are retained, new directories are watched, section listings refresh, removed static files disappear from `_site`, and authored section indexes are preserved.
- Hardened deploy credentials and output: credential files use private permissions, GitHub commits supply an explicit CI identity, Netlify tokens are no longer echoed, and deploy status/change detection now has direct coverage.
- Added integration coverage for the renderer bridge, scanner, navigation, server routing, deploy flows, and incremental parity; CI now enforces formatting, vet, coverage, and the full CLI suite with Go 1.25.5.
- The default heading font is now self-hosted Bricolage Grotesque, and the built-in catalog now includes 17 curated proportional and monospace families with their OFL license texts.

## v1.0.0-beta.15
*August 2, 2026*

- **Unknown or misplaced config fields are now rejected.** A `leafpress.json` typo (or a wrongly-nested key), and any unknown field in the renderer input, now fail with a clear error instead of being silently ignored — closing a gap where a v1-shaped payload rendered an empty site.
- Fixed `leafpress deploy` writing `baseURL` at the top level for GitHub Pages; it now writes `site.baseURL`, so project-site (subdirectory) hosting gets the correct base path.
- Documentation corrected for the v2 config schema: `leafpress init` takes no directory argument and scaffolds at the project root (there is no `content/` directory); sitemap.xml and RSS require `site.baseURL`; deploy and status guides updated.

## v1.0.0-beta.14
*August 2, 2026*

- **Breaking: `leafpress.json` is now grouped into sections.** Settings live under `site` (title, author, baseURL, description, image, headExtra), `theme`, `features` (graph/search/toc/backlinks/wikilinks/rss), `navigation`, `build` (outputDir, port, ignore), and `deploy`. Every field is optional with a default, so an empty `{}` still builds a valid site. See the [Configuration guide](/guide/configuration/).
- **Navigation is now explicit about how it's built.** `navigation.mode` is `"automatic"` (default — derives the nav from your top-level notes and sections; the home is reached via the site title and is no longer duplicated as a link) or `"explicit"` (`navigation.items`). Automatic navigation now works in the CLI too, not just hosted renders. Set `navigation.includeTags: true` to add a Tags item automatically.
- **`baseURL` is a single, unambiguous canonical URL.** `sitemap.xml`, the RSS feed, and the `robots.txt` Sitemap line are generated only when `site.baseURL` is set; without it they're skipped with a warning instead of emitting invalid relative URLs.
- **Renderer contract v2.** `leafpress-render` takes one versioned envelope — `config` (the shared leafpress.json object), `render` (host-only `slug` and `footerAttribution`), `content` (pages, styleCSS, assets), and `options` — replacing the previous `garden`/`config` dual mode. Slugs and output paths now reject `.`/`..` segments. See `docs/05_RENDERER_CONTRACT.md`.
- Fixed wiki-links inside inline code leaking into processing on pages that use 4-backtick or nested code fences (e.g. docs that show code-fence examples); code protection now follows CommonMark fence rules.

## v1.0.0-beta.13
*August 2, 2026*

- Hosted fallback renders now accept site `description` and `author` without requiring canonical config; the description supplies garden-home SEO metadata and the author supplies the existing copyright footer.
- Renderer consumers can replace “Grown with leafpress” using the structured, escaped `garden.footerAttribution` name and validated HTTP(S) URL. The CLI default is unchanged and raw footer HTML/scripts remain unsupported.

## v1.0.0-beta.12
*August 1, 2026*

- **Mermaid is self-hosted.** Diagram pages load a pinned `mermaid.min.js` (v11.4.1) from `static/leafpress/mermaid/` instead of jsDelivr. The script and its MIT license are only materialized when a page contains a diagram. See `docs/MAINTENANCE.md` for how to bump the vendored copy.
- **Link previews no longer depend on the search UI.** `search-index.json` is always emitted so hover previews keep working when `"search": false`; that flag only toggles the search overlay and ⌘K UI.
- Documentation aligned with runtime behavior: `style.css` is **appended** after defaults (not a full replace); bare video/audio embeds resolve to `static/video/` and `static/audio/`; writing guide lists the full callout type set and Obsidian aliases.
- Added `docs/MAINTENANCE.md` for release smoke checks and built-in asset chores (fonts, favicons, Mermaid).

## v1.0.0-beta.11
*August 1, 2026*

- **Fonts are self-hosted by default.** The default families (Crimson Pro, Inter, JetBrains Mono) now ship bundled with leafpress and are served from your own site — a default build makes no request to Google Fonts. Other family names produce a build warning and fall back to system fonts; set the deprecated `theme.remoteFonts: true` to temporarily keep the old Google Fonts behavior while you migrate. The bundled set covers latin and latin-ext ranges, and each family's OFL license text ships alongside the font files.
- **Custom local fonts.** Declare your own font files under `static/fonts/` with `theme.fonts` (family, file, weight, style, display); leafpress validates the declaration, verifies the file exists, and generates portable `@font-face` CSS. Declared families never load remotely.
- `@font-face` rules moved from every page head into the generated `style.css` (cached once, smaller pages).
- **Breaking:** `static/leafpress/` is now reserved for leafpress built-in assets; builds fail with a clear error if user files are placed there. Move them anywhere else under `static/`.
- **Portable asset contract for hosted consumers.** `leafpress-render` output now carries `assetManifest` (logical path, MIME type, SHA-256, size, site-relative output path for every asset the site requires) and a content-derived `assetRegistryId`; callers declare their own assets — custom fonts, favicon overrides — through the new `assets` input, and can request built-in bytes as base64 artifacts with `emitAssets`. Every artifact now carries an explicit `encoding` field. Synchronization is hash-driven per manifest entry; see `docs/05_RENDERER_CONTRACT.md`.
- Declared asset paths (manifests, `theme.fonts`) are validated against one canonical, portable representation on both interfaces: no traversal, URL syntax, CSS-hostile characters, or Windows-reserved names. Bulk `static/` copying is unaffected.
- Fixed `theme.background` being silently dropped when leafpress writes `leafpress.json`.
- Title-form wikilinks (`[[Note B]]` for slug `note-b`) now resolve in CLI builds — links, backlinks, and graph edges — matching hosted rendering; alias conflicts resolve deterministically by slug.
- A cross-interface parity suite now proves CLI exports and hosted rendering produce equivalent paths, artifacts, stylesheets, and assets.

## v1.0.0-beta.10
*July 31, 2026*

- Hosted `leafpress-render` consumers can opt the generated Tags index into fallback navigation with `garden.showTagsInNav`; the native `/tags/` item is added only when tag artifacts exist
- Canonical `config.nav` remains authoritative, so CLI projects continue to manage Tags navigation explicitly alongside their other navigation items

## v1.0.0-beta.9
*July 17, 2026*

- Fixed `go install github.com/shivamx96/leafpress/cli/cmd/leafpress@latest` for the multi-module repository by publishing scoped core/CLI module versions without local `replace` directives; Go-installed binaries now report their module version instead of `dev`
- `leafpress-render` now accepts the canonical `leafpress.json` configuration shape, custom `style.css` content, and produces graph, search, RSS, sitemap, robots, and 404 artifacts
- Folder sections, `index`/`_index` homes, root navigation, and all page-level frontmatter settings now share leafpress CLI rendering semantics

## v1.0.0-beta.8
*July 16, 2026*

- New `leafpress-render` binary ships with every release: a stdin/stdout JSON bridge that renders a set of pages into full HTML documents, an index page, tag pages, and theme CSS — embed leafpress as the render engine inside any app, no filesystem or network access
- Rendering core extracted into a standalone Go module (`github.com/shivamx96/leafpress/core`) usable as a library; the CLI now builds on it
- Title-form wikilinks: `[[Page Title]]` resolves to the page's slug, not just filename-form links
- The render bridge escapes author-typed raw HTML (`<script>` renders as literal text) — CLI rendering behavior is unchanged
- Release artifacts now include a sha256 `checksums.txt` for verified downloads

## v1.0.0-beta.7
*April 3, 2026*

- Footnotes support via `[^1]` syntax with auto-numbered references and back-links
- Anchored headings: hover over h2/h3 to reveal a `#` deep-link
- Fixed wiki-links inside inline code being processed as links
- Fixed TOC links not matching heading IDs for headings with special characters (e.g. `&`)
- Combined Google Fonts into a single request — eliminates 2 render-blocking network calls

## v1.0.0-beta.6
*April 2, 2026*

- YouTube auto-embed: paste a YouTube URL on its own line and it renders as a responsive iframe (privacy-enhanced via youtube-nocookie.com)
- Mermaid diagram support: fenced `mermaid` code blocks render client-side with dark mode via CSS invert filter
- Local video/audio embeds: `![[video.mp4]]` and `![[recording.mp3]]` render as native `<video>` and `<audio>` elements
- Dev server now uses `http.ServeFile` for media — enables range requests for video/audio seeking
- Performance: switched to `text/template` — ~40% faster template rendering (1000 pages in ~125ms)
- Benchmark: added `leafpress-minimal` config for fair comparison against Hugo/Zola

## v1.0.0-beta.5
*March 29, 2026*

- Auto-detect system dark/light mode preference on the first visit
- Switching to a newer, optimized and redesigned favicon

## v1.0.0-beta.4
*March 26, 2026*

- RSS feed with configurable toggle (`"rss": true/false` in config)
- RSS icon in nav bar with auto-discovery link in `<head>`
- Obsidian image width syntax support (`![[image.png|500]]`)
- XML content type in dev server for proper feed rendering

## v1.0.0-beta.3
*March 20, 2026*

- Design system: font sizes, border radii, and spacing now use CSS custom properties for easy global overrides
- New theming docs with font scale and proportional scaling examples
- Fixed directory traversal vulnerability in dev server path handling
- Fixed Netlify deploy cancellation silently reporting success
- Fixed `--provider` flag loading credentials for wrong provider
- Deterministic wiki-link resolution for ambiguous page names
- Fixed heading ID generation for 10+ duplicate headings
- Parallel file copying in build for faster site generation
- Footer border now aligns with content width instead of full viewport
- Consistent 1rem spacing between all content blocks

## v1.0.0-beta.2
*January 27, 2026*

- Fixed hot reload not detecting static file changes
- Fixed browser caching during development (pages now refresh properly)
- Vercel deployments now target production environment by default
- Cross-platform path handling for Windows compatibility
- Verbose mode (`-v`) shows detailed rebuild and live reload info

## v1.0.0-beta.1
*January 26, 2026*

- All features enabled by default: graph, toc, search, wikilinks, backlinks
- `leafpress status` now tracks source files instead of build output
- Status command works without building first
- Hidden files (`.env`, `.gitignore`, etc.) excluded from tracking by default
- Improved Netlify deployment reliability with better error handling

## v1.0.0-beta
*January 26, 2026*

- Deployment manifest tracking: stores list of deployed files with hashes
- New `leafpress status` command: show pending changes since last deployment

## v1.0.0-alpha.4
*January 26, 2026*

- Deploy to Netlify with Personal Access Token authentication
- Smart file uploads: only changed files are uploaded in parallel to Netlify

## v1.0.0-alpha.3
*January 25, 2026*

- One-command deploy using `leafpress deploy` for multiple providers
- Deploy to GitHub Pages with browser-based OAuth
- Deploy to Vercel with browser-based authentication (same UX as GitHub)
- Auth codes automatically copied to clipboard on macOS, Linux, and Windows
- CI/CD support via `LEAFPRESS_<provider>_TOKEN` environment variable

## v1.0.0-alpha.2
*January 11, 2026*

- Adding `update` command to update leafpress
- Make blockquotes cleaner and modern

## v1.0.0-alpha.1
*January 8, 2026*

- Callouts restyled to be more modern
- Set height to full dynamic viewport

## v1.0.0-alpha
*January 8, 2026*

Initial release.

- Wiki-links with automatic backlinks
- Full-text search
- Graph visualization
- Table of contents
- Callouts (Obsidian-compatible)
- Tags with auto-generated tag pages
- Growth stages
- Dark mode
- Link previews on hover
- Google Fonts support
- Custom accent colors and gradient backgrounds
- Sitemap, RSS, robots.txt
- Open Graph and Twitter Card meta tags
- Custom 404 page
- Image lazy loading
- Live reload dev server
- Custom HTML into `<head>` for analytics, etc
