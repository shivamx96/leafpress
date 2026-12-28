---
title: "Writing Content"
date: 2025-12-21
---

Create pages using Markdown files with YAML frontmatter. Save files as UTF-8.
An optional byte-order mark before the opening `---` is ignored.

## Creating Pages

### Using the CLI

```bash
leafpress new "My First Note"
```

Creates `my-first-note.md` with `draft: true` and `growth: "seedling"` in its
frontmatter. Preview it with `leafpress serve --drafts`, or include it in a
build with `leafpress build --drafts`. Remove `draft` or set it to `false` when
it is ready to publish. With `build.publish: "explicit"`, also set `publish: true`.
See [[guide/cli|CLI Reference]] for all commands and flags.

### Manually

Create any `.md` file in your site directory:

```markdown
---
title: "My First Note"
date: 2025-01-06
tags: [ideas, projects]
---

Your content here.
```

### Page filenames and URLs

A page's URL comes from its path: `notes/éclair.md` publishes at
`/notes/éclair/`. Letters (including Unicode), numbers, hyphens, underscores,
and dots are kept as written, including their case. Each run of spaces or other
characters becomes a single hyphen, or is dropped at the start or end of a name,
and trailing dots are removed. `Field Notes/Q&A (draft).md` publishes at
`/Field-Notes/Q-A-draft/`. Folder names follow the same rule, but a folder
without an `_index.md` keeps its name as written in its generated section title
and navigation label, so `Q&A/` is titled "Q&A".

Set `slug` in frontmatter to choose the page's URL name yourself. The folder
still decides the section:

```markdown
---
slug: first-note
---
```

With this frontmatter, `notes/My Note.md` publishes at `/notes/first-note/`.
You can also give a URL to a filename with no URL-safe characters. For example,
`notes/⭐.md` with `slug: star` publishes at `/notes/star/`.
Every folder in the path still needs a usable name.

A frontmatter slug must already be URL-safe (`My-Note`, not `My Note`) and cannot
contain slashes. Section and home index pages take their URL from their folder,
so they do not accept `slug`.

If two pages would share a URL, the build stops and names both files. This
includes cleaned names that meet, such as `My Note.md` and `My-Note.md` or the
folders `Field Notes/` and `Field-Notes/`, and
URLs that differ only in letter case, such as `Notes.md` beside a `notes/`
folder, because case-insensitive filesystems and hosts cannot keep them apart.
The same rule applies to equivalent Unicode spellings. For example,
`éclair` and a slug written with `e` followed by a combining acute accent
can point to the same file. A unique slug keeps its original spelling.
Rename one of the conflicting pages or give it a different `slug`.

Windows device names such as `CON`,
`NUL`, or `COM1` are also rejected as page and folder names.

## Frontmatter

Put frontmatter at the start of the file, between two lines containing
`---`. Trailing spaces and tabs on either delimiter are allowed. A missing
closing delimiter stops the build. If blank lines appear before a
frontmatter block containing `draft` or `publish`, the build reports the
file and line. It also checks for unindented publication keys when the YAML
is malformed. Remove the leading blank lines and fix any YAML or delimiter
errors before publishing.

All fields are optional:

- `title` — Page title (falls back to a title generated from the filename; an untitled home page uses the site title)
- `slug` — URL name for the page, replacing the name derived from its filename (see [Page filenames and URLs](#page-filenames-and-urls))
- `date` — Publication date (YYYY-MM-DD)
- `modified` — Last modified date
- `tags` — List of tags: `[tag1, tag2]`
- `growth` — Note maturity: `seedling`, `budding`, or `evergreen`
- `toc` — Override global TOC setting: `true` or `false`
- `description` — SEO meta description (auto-generated from content if omitted)
- `image` — Social preview image for this page. Use a local path such as
  `/static/images/cover.jpg` or a full HTTP or HTTPS URL without credentials.
  Leafpress adds the configured base URL to local paths only. Omit this
  field to use the local image configured in `site.image`. Start local paths
  with `/` when a filename contains a colon and encode a literal `%` as
  `%25`, for example `/static/images/100%25.jpg`.
- `publish` — Set `true` to opt in when `build.publish` is `"explicit"`; `false` always excludes the note, even with `--drafts`. Applies to index notes too.
- `draft` — Set `true` to exclude from build
- `readingTime` — Override the calculated reading time with a positive whole number of minutes. Omit this field to calculate it automatically.

### Obsidian-compatible aliases

- `created`, `createdAt` — Aliases for `date`
- `updated`, `updatedAt` — Aliases for `modified`

Leafpress uses the first non-empty value in each group, in the order
`date`, `created`, `createdAt` and `modified`, `updated`, `updatedAt`.
Without a creation date it uses the file modification time. Without a
modification date the field stays unset. Invalid non-empty dates stop the
build and identify the file and field, including lower-priority aliases.

Use `2026-01-15`, an RFC3339 timestamp such as `2026-01-15T10:30:00Z`, or a
date and time such as `2026-01-15 10:30` or `2026-01-15T10:30:00`. Times
without a zone use UTC. English dates such as `Jan 15, 2026` and
`January 15, 2026` also work.

### Section index pages (`_index.md`)

- `sort` — Use `date` (default), `title`, or `growth` for the section's page
  list. An unrecognized value stops the build and names the source file.
- `showList` — Set `false` to hide the page list on a section index (default `true`)

## Markdown Features

### Standard Markdown

All CommonMark syntax works: headings, bold, italic, lists, links, images, code blocks.

Wrap short names or commands in backticks, as in `` `leafpress build` ``.
Inline code works in headings, lists and table cells as well as paragraphs.
For multiple lines, use a fenced code block, even inside a list.

External Markdown text links open in a new tab and show an arrow, even
when their labels use emphasis or inline code. Image links keep their own
presentation. If you write an HTML link with custom attributes such as
`rel` or `target`, Leafpress leaves those attributes and the label as written.

Use Tab to reveal a heading link and Enter to follow it.
Level-two and level-three headings in notes have links even when
`toc: false` hides the table of contents. The links retain Unicode letters
and numbers. Repeated headings get unique suffixes. A heading made entirely
of punctuation or emoji uses `heading` as its starting ID. On pages with
the table of contents hidden, existing heading IDs still work as bookmarks.

### Superscript

Write `x^2^` for x² or `10^-3^` for 10⁻³. Put the opening caret directly
after the base, as in `(x+y)^2^` or `*x*^2^`. Use plain text without spaces
between the carets. This works in headings and table cells.

Leave a space before the next word, including in languages normally
written without spaces. Leafpress leaves ambiguous pairs in expressions
like `x^2+y^2` and `x^-1+y^-1` literal. Use inline code for equations that
must keep their exact notation, or escape the opening caret with a
backslash. [Footnotes](#footnotes) keep their usual syntax.

### Subscript

By default, `~old~` and `~~old~~` both strike through text. To write
formulas like `H~2~O` (H₂O), enable `subscript` inside the `features` object
in `leafpress.json`.

```json
{
  "features": { "subscript": true }
}
```

Use double tildes for strikethrough before switching. With this setting,
single tildes mark a subscript without spaces, just like carets mark a
superscript. You can combine the two, as in `SO~4~^2-^` for SO₄²⁻.
Escape a tilde with a backslash to keep it literal.

### Highlighting

Write `==important text==` to highlight a phrase. Keep the markers next
to the text. You can include **emphasis** or inline code inside a highlight.
Markers between letters or digits stay literal, as in `a==b and c==d`.
Leave a space after a closing bracket before starting a highlight. In
languages written without spaces, put spaces around a highlighted phrase.
Use `\==literal==` to show the markers.

### Tables

Use pipes to separate columns in Markdown tables. On narrow screens, scroll
a wide table sideways to read the remaining columns without moving the page.

```markdown
| Note | Status |
| --- | --- |
| Garden plan | Draft |
```

### Blockquote citations

End a quotation with a separate paragraph starting with an em dash to
credit the author. A single `- Author` item after the quote text also works.
Quoted lists with multiple items, nested lists and task lists stay as lists.
In a raw HTML `<blockquote>`, use `<cite>` for the attribution.

```markdown
> A garden is never finished.
>
> — A patient gardener
```

### Raw HTML

The CLI renders raw HTML in your Markdown as written, so only build content
you trust. The hosted `leafpress-render` bridge escapes raw HTML in Markdown;
its `site.headExtra` and custom CSS remain trusted owner configuration.

### Wiki Links

Connect pages with double brackets:

```markdown
[[other-page]]
[[other-page|Custom text]]
[[folder/nested-page]]
```

See [[guide/wiki-links|Wiki Links]] for details.

### Tags

Tags can be declared in frontmatter or written directly in ordinary prose:

```markdown
---
tags: [projects]
---

Working on #leafpress and #static-sites.
```

Inline tags become links to their generated tag pages. leafpress merges them
with frontmatter tags and keeps the frontmatter spelling on the note.
Differences in case or how an accent is encoded do not create separate
tag pages. For example, typing the accent separately in `#café` gives
you the same page. The unaccented `#cafe` is a different tag.

Tag names may contain letters, numbers, underscores, and hyphens. Combining
marks stay with their letters or numbers, so `#हिन्दी` and `#café` each link
to the full tag.

Hashes in code spans, fenced code blocks, links, URLs, raw HTML tags, or escaped forms
such as `\#literal` remain literal. Nested forms such as `#project/leafpress`
are not interpreted as tags.

### Callouts

Obsidian-compatible admonitions:

```markdown
> [!note]
> This is a note callout.

> [!warning] Custom Title
> Warning with a custom title.
```

Wiki-links and tags in a callout title appear as literal text. Put them in
the body to create links, backlinks, graph connections or tags.

Available types (with common Obsidian aliases):

| Type | Aliases |
|------|---------|
| `note` | |
| `info` | |
| `tip` | `hint` |
| `important` | |
| `warning` | `caution` |
| `danger` | `error` |
| `success` | `check`, `done` |
| `failure` | `fail` |
| `question` | `faq` |
| `abstract` | `summary`, `tldr` |
| `example` | |
| `quote` | |
| `todo` | |
| `bug` | |

Unknown types still render with a default icon and a title-cased label.

### Images

Standard markdown images:

```markdown
![Alt text](/static/images/photo.jpg)
```

Obsidian-style embeds also work:

```markdown
![[photo.jpg]]
![[photo.jpg|Alt text]]
![[photo.jpg|500]]
```

Inside inline code or a code block, `![[photo.jpg]]` stays literal, including in lists and blockquotes.

Use the actual filename in an embed, including spaces, `#`, `?` or `%`.
For example, `![[photo #1.jpg]]` links to `/static/images/photo%20%231.jpg`.

The pipe value is treated as width if numeric, alt text otherwise. Images in `static/images/` are copied to the output.

Content images are shown at most 600px wide. A standalone image links to its
full-size file in a new tab. If you include an image in a link, the entire
label keeps your destination, as in `[Logo ![badge](/badge.png)](/project/)`.
Video and audio embeds are unaffected.

### Video & Audio

Embed local media with Obsidian syntax:

```markdown
![[demo.mp4]]
![[recording.mp3]]
![[static/video/intro.webm]]
```

Supported formats: `.mp4`, `.webm`, `.ogv`, `.mov` (video) and `.mp3`, `.wav`, `.ogg`, `.m4a`, `.flac` (audio). Bare filenames resolve by media type — video under `static/video/`, audio under `static/audio/` (and images under `static/images/`). Paths that already contain a `/` are used as-is (with a leading slash).

### YouTube Embeds

Paste a YouTube URL on its own line:

```markdown
https://www.youtube.com/watch?v=dQw4w9WgXcQ
```

A standalone URL becomes a responsive player. Use a labeled Markdown link
such as `[Watch the talk](https://youtu.be/abcdefghijk)` to keep a link on
its own line. URLs within a sentence also stay links.

To start at a specific point, include `?t=90` or `?t=1m30s` on a short
link, or `&start=90` on a watch URL. Both start at 1 minute 30 seconds.

### Mermaid Diagrams

Fenced code blocks with the `mermaid` language render as diagrams. Leafpress
omits the diagram source from search, previews, feed excerpts, automatic
descriptions and reading time.

````markdown
```mermaid
graph TD
    A[Start] --> B{Decision}
    B -->|Yes| C[Done]
    B -->|No| D[Retry]
```
````

Supports all Mermaid diagram types: flowcharts, sequence diagrams, Gantt charts, class diagrams, and more. The Mermaid runtime is **self-hosted** under `static/leafpress/mermaid/` (no CDN) and is only written into the site when a page actually contains a diagram.

### Code Blocks

Fenced code blocks with syntax highlighting:

````markdown
```javascript
function hello() {
  console.log("Hello, world!");
}
```
````

Hover over the code or use Tab to reveal the Copy button. Press Enter to copy.
This also works on plain code blocks and when the language is unknown.
Mermaid diagrams have no Copy button.

### Footnotes

Add references with `[^name]` and define them anywhere in the file:

```markdown
This needs a source[^1]. Another claim[^note].

[^1]: Source: Wikipedia, 2026.
[^note]: This supports **bold**, `code`, and [links](https://example.com).
```

Footnotes render as superscript numbers linking to a footnote section at the bottom of the page. Named footnotes are auto-numbered.

## Folders

Organize content in folders under your site root. Create `folder/_index.md` for section pages:

```
.
├── index.md
├── projects/
│   ├── _index.md      # /projects/
│   ├── website.md     # /projects/website/
│   └── cli.md         # /projects/cli/
└── notes/
    └── ideas.md       # /notes/ideas/
```

Link to nested pages: `[[projects/website]]`

Every folder containing published content gets a section home, including ancestors
with no direct notes. For example, `clients/acme/projects/plan.md` produces
`/clients/`, `/clients/acme/`, and `/clients/acme/projects/`, while the note stays
at `/clients/acme/projects/plan/`. Home and automatic navigation show root notes
and top-level folders only. Each section lists its immediate child folders and
direct notes; deeper notes appear in their own section.

Add `_index.md` at any depth to supply that section's title and introduction,
choose `sort: date`, `title`, or `growth`, or hide its listing with
`showList: false`. An empty published `_index.md` still creates a section and its
ancestors. Hiding a listing does not hide its notes or change their URLs.
Generated folders use their newest child's date when sorting; an explicit index
uses its own metadata.

Create a root `index.md` (as `leafpress init` does) or `_index.md` for the home
page. A folder named `index` works like any other section. Its `index/_index.md`
publishes at `/index/` alongside the home page at `/`. Without a published root
index, the CLI still generates section homes and leaves out the root `index.html`.

Section RSS feeds include descendant notes at every depth. Generated section
homes appear in the sitemap, but not as notes in search, the graph, or feeds.
A note cannot share a route with any required ancestor section: `clients.md`
and `clients/acme/projects/plan.md` conflict. Rename the note or make it
`clients/_index.md` to give that section an introduction.
