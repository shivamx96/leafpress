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

### Heading Links

Add a hash and the heading text to jump to a specific part of a note.
Leave out the page name to jump within the current note.

```markdown
[[installation#Quick Start]]
[[installation#Quick Start|Start here]]
[[#Troubleshooting]]
[[notes/travel#日本語]]
```

You can also use the heading ID from its permalink. For example, if a note
has two headings called "Setup", `[[note#Setup]]` points to the first one
and `[[note#setup-1]]` points to the second. Heading links work with the
table of contents hidden. A page whose full name includes a hash, such as
`[[C#]]`, still takes precedence. Use `[[C##Intro]]` to link to its Intro
heading. Use a single heading name or ID, even for nested headings.
For `## What's new`, both `[[note#What's new]]` and `[[note#whats-new]]`
work.

Cross-page links preview the destination note and count once per page in
backlinks and the graph. Same-page jumps create no backlink or graph edge.
A missing heading produces a broken-link warning and fails a strict build.

### Case Insensitive

Links are case-insensitive:
- `[[My Note]]` finds `my-note.md`
- `[[MY-NOTE]]` finds `my-note.md`

Equivalent Unicode spellings also match in paths, filenames and titles.
For example, `[[café]]` finds a note written with `e` followed by a combining
acute accent. The link keeps the published URL. Accents still matter,
so `[[cafe]]` and `[[café]]` can refer to different pages.

### Ambiguous Links

An exact slug wins. If `[[note]]` matches both `clients/note.md` and
`projects/note.md` by filename, leafpress warns and uses the first slug
alphabetically. Use the full path to choose a page, as in `[[projects/note]]`.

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

