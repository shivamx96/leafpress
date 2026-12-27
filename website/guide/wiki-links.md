---
title: "Wiki Links"
date: 2025-12-21
---

Wiki-style links are the heart of a digital garden. Connect ideas, build a web of knowledge.

## Syntax

Link to any page using double brackets:

```markdown
[[page-slug]]
```

Link with the filename without `.md`, the page's URL slug, or its title:
- `my-note.md` → `[[my-note]]`
- `projects/website.md` → `[[projects/website]]`
- `My Note.md` (published at `/My-Note/`) → `[[My Note]]` or `[[My-Note]]`
- A page with `slug: first-note` in its frontmatter → `[[first-note]]` or its filename

### Custom Display Text

```markdown
[[page-slug|Display text]]
```

Example: `[[installation|Get started]]` renders as "Get started" but links to the installation page.

Inside a Markdown table, escape each pipe in a wiki-link so it stays inside its cell:

```markdown
| Note |
| --- |
| [[clients/acme/plan\|Acme plan]] |
```

These links resolve normally and participate in backlinks and the graph.

### Case Insensitive

Links are case-insensitive:
- `[[My Note]]` finds `my-note.md`
- `[[MY-NOTE]]` finds `my-note.md`

Equivalent Unicode spellings also match in paths, filenames and titles.
For example, `[[café]]` finds a note written with `e` followed by a combining
acute accent. The link keeps the published URL. Accents still matter,
so `[[cafe]]` and `[[café]]` can refer to different pages.

### Ambiguous Links

If multiple pages match (e.g., `note.md` and `folder/note.md`), leafpress warns during build but links to the first match. Use the full path to be explicit: `[[folder/note]]`.

## Backlinks

Every page automatically shows "Referenced from" at the bottom—a list of all pages that link to it. No configuration needed.

Backlinks make your garden bidirectional. When you link A → B, readers of B can discover A.

## Broken Links

A normal build prints a warning count (`Warnings: N`). Use `leafpress build
--verbose` (or `-v`) to see each warning:

```text
warning: broken link: [[nonexistent-page]]
```

`leafpress build --strict` also prints warning details and fails without
replacing the last successful output. Use it in CI to prevent publishing broken
links.

Broken links render with a subtle broken-link style, so readers know something's missing.

## Link Previews

Hover over a wiki-link or backlink to see the target's title and excerpt.
An authored section home (`_index.md`) also shows backlinks and highlights
its current graph node. Its preview uses the section description or an
excerpt of the introduction. Section homes stay out of search results.

## Graph View

Enable `features.graph` in config to visualize all connections between pages. The current page is highlighted, and you can click any node to navigate.

