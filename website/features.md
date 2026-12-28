---
title: "Features"
date: 2025-12-21
---

Everything you need to build a digital garden, nothing you don't.

## Content

**Wiki Links** — Connect pages with `[[page-name]]` or `[[page-name|custom text]]`. Links resolve automatically, broken links get flagged during build.

**Backlinks** — Every page shows what links to it. No configuration needed.

**Tags** — Add `tags: [idea, project]` to frontmatter or write `#idea` directly in your notes. Inline tags become links and feed the same automatically generated tag pages.

**Mermaid Diagrams** — Fenced `mermaid` code blocks render as interactive diagrams. Supports flowcharts, sequence diagrams, Gantt charts, and more. Diagrams take their fonts and colors from the active theme in both light and dark mode. Self-hosted (no CDN).

**Callouts** — Obsidian-compatible admonitions for notes, warnings, tips, and more.

> [!tip] Like this
> Use `> [!note]`, `> [!warning]`, `> [!tip]`, or `> [!danger]`

**Table of Contents** — Auto-generated from your headings. Toggle globally or per-page.

**Anchored Headings** — Hover over a level-two or level-three heading (`##` or `###`) to reveal a `#` link for deep linking and sharing.

**Footnotes** — Add references with `[^1]` and definitions with `[^1]: ...`. Renders as superscript links with a footnote section at the bottom.

**Growth Stages** — Track note maturity with `growth: seedling`, `budding`, or `evergreen`.
Hover over the symbol or tab to it to read the description. In a list,
tab to the note link to see its growth stage.

## Discovery

**Full-Text Search** — Fast client-side search. Works offline, no external services.

**Graph View** — Hover over a node to highlight its connections. Click once to keep them highlighted and again to open the note. Click the background to clear the selection.

With the graph open, press Tab to focus a node. Use the arrow keys to
move between nodes or Home and End to jump to the first and last. Press
Enter or Space once to select a node and again to open the note.

Press Ctrl+K or ⌘K to open search. In search and graph view, Tab and
Shift+Tab cycle through the dialog controls. Escape closes the dialog
and returns focus to the control you used to open it. If that control
is inside a menu that has closed, focus returns to the menu button.

**Link Previews** — Hover over any wiki-link to preview the target page.

## Media

**YouTube Embeds** — Paste a YouTube URL on its own line and it auto-embeds as a responsive iframe. Privacy-enhanced via youtube-nocookie.com.

**Video & Audio** — Embed local media with Obsidian syntax: `![[video.mp4]]` renders as a native video player, `![[recording.mp3]]` as an audio player.

**Image Width** — Control image size with Obsidian syntax: `![[photo.png|500]]` sets the width to 500px.

**Full-Size Images** — Every content image opens its full-size file in a new tab when clicked. Images you link yourself are left as written.

## Publishing

**Portable Publishing** — `leafpress build` writes plain static files to `_site/`.
Publish that directory with your hosting provider's own CLI, dashboard, or CI
integration without giving leafpress access to a hosting account.

**SEO Ready** — Automatic robots.txt, Open Graph tags, Twitter cards, plus sitemap.xml when `site.baseURL` is set.

**RSS Feeds** — Auto-generated `feed.xml` with nav icon, plus a feed beside every section home (`posts/feed.xml`) and every tag page (`tags/idea/feed.xml`) so readers can follow just one folder or topic. Toggle with `features.rss` in config (requires `site.baseURL`).

**Page Sharing** — Opt into compact native-share and copy-link buttons beside each note's metadata. Browsers without native sharing still offer copy-link.

**Custom 404** — Styled error page, ready for any hosting platform.

**Fast Builds** — Hundreds of pages in milliseconds. Parallel processing, minimal allocations.

**Live Reload** — Changes appear instantly during development.

## Theming

**Typography** — Use any Google Fonts family by name: leafpress downloads it once and self-hosts it, and the seven families the themes use are bundled so a new garden works offline. You can also add your own font files under `static/fonts/`. Only selected families ship with the built site; readers make no third-party font requests.

**Colors** — Set your accent color. Light and dark backgrounds with gradient support.

**Dark Mode** — Follows your system preference by default. The toggle switches between light and dark; switching back to your system's current appearance restores automatic switching.

**Navigation** — Multiple styles (`base`, `sticky`, `glassy`, and `bottom`). Box or underlined active link indicators. Explicit items can link to pages in the garden or to external URLs.

**Custom CSS** — Drop in a `style.css` to override anything.

## What's Not Included

leafpress is intentionally minimal. These are out of scope:

- **Comments** — Use Giscus, Utterances, or similar
- **Analytics** — Use Plausible, Fathom, or similar
- **CMS** — Edit markdown files directly
- **Image optimization** — Use a CDN or external tool for advanced needs (lazy loading is built-in)
- **Pagination** — Digital gardens are relational, not chronological
