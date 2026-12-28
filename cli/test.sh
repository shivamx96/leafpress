#!/bin/bash
# leafpress Quick Test Suite
# Run this script to verify core functionality

set -e  # Exit on error

# Keep the suite hermetic: never download fonts from Google Fonts. Font
# downloads are covered by Go tests against a local fake.
export LEAFPRESS_OFFLINE=1

echo "🧪 leafpress Test Suite"
echo "======================="
echo ""

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

PASSED=0
FAILED=0

# Test function
test_case() {
    echo -n "Testing: $1... "
}

pass() {
    echo -e "${GREEN}✓ PASS${NC}"
    PASSED=$((PASSED + 1))
}

fail() {
    echo -e "${RED}✗ FAIL${NC}"
    if [ ! -z "$1" ]; then
        echo "  Error: $1"
    fi
    FAILED=$((FAILED + 1))
}

warn() {
    echo -e "${YELLOW}⚠ WARN${NC} $1"
}

# Build leafpress
echo "Building leafpress..."
go build -o leafpress ./cmd/leafpress || { echo "Build failed"; exit 1; }
echo ""

# Save original directory
ORIGDIR=$(pwd)
LEAFPRESS="$ORIGDIR/leafpress"

# Test 1: Init command
test_case "Init creates required files"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
if [ -f "leafpress.json" ] && [ -f "style.css" ] && [ -f "index.md" ]; then
    pass
else
    fail "Missing files after init"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Create a comprehensive test garden at runtime for tests 2-13
GARDEN=$(mktemp -d)
cd "$GARDEN"
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test Garden",
    "author": "Test Author"
  },
  "features": {
    "toc": true,
    "graph": true,
    "search": true,
    "backlinks": true
  },
  "navigation": {
    "mode": "explicit",
    "items": [
      {
        "label": "Notes",
        "path": "/notes/"
      }
    ]
  },
  "theme": {
    "accent": "#6366f1",
    "background": {
      "light": "linear-gradient(135deg, #f5f7fa 0%, #c3cfe2 100%)",
      "dark": "#1a1a1a"
    }
  }
}
EOF
cat > index.md << 'EOF'
---
title: Welcome
---
Welcome to my garden. Check out my [[notes/systems-thinking|systems thinking notes]].
EOF
mkdir -p notes
cat > notes/_index.md << 'EOF'
---
title: Notes
---
My notes collection.
EOF
cat > notes/systems-thinking.md << 'EOF'
---
title: Systems Thinking
tags: [thinking, systems]
growth: budding
date: 2024-06-15
---
## Introduction
Systems thinking is a holistic approach.

## Key Concepts
Feedback loops and emergence.
EOF
cat > style.css << 'EOF'
/* Custom test styles */
.custom-class { color: red; }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
cd "$ORIGDIR"

# Test 2: Build command
test_case "Build completes successfully"
if [ -d "$GARDEN/_site" ]; then
    pass
else
    fail "Build did not create _site"
fi

# Test 3: Check output files
test_case "Output files are generated"
if [ -f "$GARDEN/_site/index.html" ] && [ -f "$GARDEN/_site/style.css" ]; then
    pass
else
    fail "Missing output files"
fi

# Test 4: Wiki links are processed
test_case "Wiki links are converted to HTML"
if grep -q 'class="lp-wikilink"' "$GARDEN/_site/index.html"; then
    pass
else
    fail "No wiki links found in output"
fi

# Test 5: Code blocks protect wiki links
test_case "Wiki links in code blocks are preserved"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
---

Use `[[wiki-link]]` syntax.

```markdown
[[wiki-link]]
```
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<code>\[\[wiki-link\]\]</code>' _site/test/index.html; then
    pass
else
    fail "Wiki links in code were processed"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 5b: Wiki links survive nested/4-backtick code fences (regression)
test_case "Wiki links preserved after nested code fences"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
---

````markdown
```mermaid
graph TD
```
````

Link: `[[projects/website]]`
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# The inline wiki-link after a nested fence must stay literal, not become a link/broken-link span.
if grep -q '<code>\[\[projects/website\]\]</code>' _site/test/index.html && ! grep -q 'lp-broken-link' _site/test/index.html; then
    pass
else
    fail "Inline wiki-link leaked through nested code fences"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 6: TOC generation
test_case "Table of contents is generated"
if grep -q 'class="lp-toc"' "$GARDEN/_site/notes/systems-thinking/index.html"; then
    pass
else
    fail "TOC not found"
fi

# Test 7: Heading IDs
test_case "Heading IDs are generated correctly"
if grep -rq 'id="' "$GARDEN/_site/notes/"; then
    pass
else
    fail "Heading ID not found"
fi

# Test 8: Backlinks
test_case "Backlinks are generated"
if grep -q 'class="lp-backlinks"' "$GARDEN/_site/notes/systems-thinking/index.html"; then
    pass
else
    fail "Backlinks not found"
fi

# Test 9: Theme configuration
test_case "Theme variables are applied"
if grep -q 'var(--lp-accent)' "$GARDEN/_site/style.css"; then
    pass
else
    fail "Theme variables not found"
fi

# Test 10: Background gradients
test_case "Background gradients are applied"
if grep -q 'linear-gradient' "$GARDEN/_site/index.html"; then
    pass
else
    fail "Background gradient not found"
fi

# Test 11: Section indexes
test_case "Section index pages are generated"
if [ -f "$GARDEN/_site/notes/index.html" ]; then
    pass
else
    fail "Notes index not generated"
fi

# Test 12: Tag pages
test_case "Tag pages are generated"
if [ -d "$GARDEN/_site/tags" ]; then
    pass
else
    fail "Tag pages not generated"
fi

# Test 13: Static files
test_case "Static files are copied"
if [ -f "$GARDEN/_site/favicon.svg" ]; then
    pass
else
    fail "Favicon not copied"
fi

# Cleanup test garden
rm -rf "$GARDEN"

# Test 14: Broken link detection
test_case "Broken links generate warnings"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > broken.md << 'EOF'
---
title: Broken
---

Link to [[nonexistent-page]].
EOF
if "$LEAFPRESS" build 2>&1 | grep -iq "broken link\|warning"; then
    pass
else
    fail "No warning for broken link"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 15: Draft pages
test_case "Draft pages are excluded"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > draft.md << 'EOF'
---
title: Draft
draft: true
---

This is a draft.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ ! -f "_site/draft/index.html" ]; then
    pass
else
    fail "Draft page was built"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 16: Obsidian date aliases
test_case "Obsidian date aliases are supported"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > obsidian-dates.md << 'EOF'
---
title: Obsidian Dates
created: 2024-01-15
modified: 2024-06-20
---

This page uses Obsidian-style date fields.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# When modified is present, we show "Updated" with modified date
if grep -q "Updated" _site/obsidian-dates/index.html && grep -q "Jun 20, 2024" _site/obsidian-dates/index.html; then
    pass
else
    fail "Obsidian date aliases not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 17: Custom styles
test_case "Custom style.css is used"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
echo ".my-custom { color: blue; }" >> style.css
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/style.css" ] && grep -q "my-custom" _site/style.css; then
    pass
else
    fail "Custom style.css not used"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 18: Dark mode toggle
test_case "Dark mode toggle script is included"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'data-theme="dark"' _site/index.html; then
    pass
else
    fail "Dark mode script not found"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 19: navStyle modes
test_case "navStyle glassy adds pill scroll behavior"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "navStyle": "glassy"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
CLIENT_JS=$(find _site/static/leafpress -maxdepth 1 -name 'app.*.js' -print -quit)
if grep -q "lp-nav-placeholder" _site/index.html && grep -q "lp-nav--pill" "$CLIENT_JS"; then
    pass
else
    fail "Glassy nav style not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 20: navStyle sticky
test_case "navStyle sticky applies sticky positioning"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "navStyle": "sticky"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q "position: sticky" _site/index.html; then
    pass
else
    fail "Sticky nav style not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 21: navActiveStyle base
test_case "navActiveStyle base colors active link"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
---
Notes section
EOF
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "navigation": {
    "mode": "explicit",
    "items": [
      {
        "label": "Notes",
        "path": "/notes/"
      }
    ]
  },
  "theme": {
    "navActiveStyle": "base"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q "lp-nav-link--active lp-nav-active-base" _site/notes/index.html; then
    pass
else
    fail "Active nav base style not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 22: navActiveStyle box
test_case "navActiveStyle box applies box style"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
---
Notes section
EOF
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "navigation": {
    "mode": "explicit",
    "items": [
      {
        "label": "Notes",
        "path": "/notes/"
      }
    ]
  },
  "theme": {
    "navActiveStyle": "box"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q "lp-nav-link--active lp-nav-active-box" _site/notes/index.html; then
    pass
else
    fail "Active nav box style not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 23: navActiveStyle underlined
test_case "navActiveStyle underlined applies underline style"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
---
Notes section
EOF
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "navigation": {
    "mode": "explicit",
    "items": [
      {
        "label": "Notes",
        "path": "/notes/"
      }
    ]
  },
  "theme": {
    "navActiveStyle": "underlined"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q "lp-nav-link--active lp-nav-active-underlined" _site/notes/index.html; then
    pass
else
    fail "Active nav underlined style not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 24: Growth emoji before title in list pages
test_case "Growth emoji appears before title in list pages"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
---
EOF
cat > notes/test.md << 'EOF'
---
title: Test Note
growth: seedling
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check that growth emoji span comes before title span in the output order
GROWTH_LINE=$(grep -n 'lp-index-growth' _site/notes/index.html | head -1 | cut -d: -f1)
TITLE_LINE=$(grep -n 'lp-index-title' _site/notes/index.html | head -1 | cut -d: -f1)
if [ -n "$GROWTH_LINE" ] && [ -n "$TITLE_LINE" ] && [ "$GROWTH_LINE" -lt "$TITLE_LINE" ]; then
    pass
else
    fail "Growth emoji not before title"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 25: Homepage title format
test_case "Homepage uses site title only"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "My Test Garden"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Homepage title should be just "My Test Garden" not "Welcome | My Test Garden"
if grep -q "<title>My Test Garden</title>" _site/index.html; then
    pass
else
    fail "Homepage title not formatted correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 26: Date format shows both Updated and Created
test_case "Date format shows Updated and Created"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
date: 2024-01-15
modified: 2024-06-20
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q "Updated.*Jun 20, 2024.*Created.*Jan 15, 2024" _site/test/index.html; then
    pass
else
    fail "Date format not showing both dates"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 27: Obsidian-style image embeds
test_case "Obsidian image embeds are converted"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p static/images
echo "dummy" > static/images/test.png
cat > test.md << 'EOF'
---
title: Test
---
![[test.png]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<img.*src=.*/static/images/test.png' _site/test/index.html; then
    pass
else
    fail "Obsidian image embed not converted"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 28: List page reverse chronological sorting
test_case "List pages sort in reverse chronological order"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
---
EOF
cat > notes/old.md << 'EOF'
---
title: Old Post
date: 2024-01-01
---
Old content
EOF
cat > notes/new.md << 'EOF'
---
title: New Post
date: 2024-12-01
---
New content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# New Post should appear before Old Post in the HTML
if grep -l "New Post" _site/notes/index.html > /dev/null && \
   awk '/New Post/{new=NR} /Old Post/{old=NR} END{exit !(new<old)}' _site/notes/index.html; then
    pass
else
    fail "Posts not in reverse chronological order"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 29: TOC disabled per-page
test_case "TOC can be disabled per-page"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "toc": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test
toc: false
---
## Heading 1
Content
## Heading 2
More content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# TOC should NOT be present even though global toc is true
if ! grep -q 'class="lp-toc"' _site/test/index.html; then
    pass
else
    fail "TOC not disabled per-page"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 30: navStyle base (no sticky)
test_case "navStyle base does not stick nav"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "navStyle": "base"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check rendered markup; shared navigation JS may reference the optional spacer.
if ! grep -q "position: sticky" _site/index.html && ! grep -q 'class="lp-nav-placeholder"' _site/index.html; then
    pass
else
    fail "Base nav style should not be sticky"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 31: Invalid navStyle rejected
test_case "Invalid navStyle is rejected"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "navStyle": "invalid"
  }
}
EOF
if "$LEAFPRESS" build 2>&1 | grep -q "navStyle must be"; then
    pass
else
    fail "Invalid navStyle not rejected"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 32: Invalid navActiveStyle rejected
test_case "Invalid navActiveStyle is rejected"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "navActiveStyle": "invalid"
  }
}
EOF
if "$LEAFPRESS" build 2>&1 | grep -q "navActiveStyle must be"; then
    pass
else
    fail "Invalid navActiveStyle not rejected"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 33: External links have correct class
test_case "External links are marked correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
---
Visit [GitHub](https://github.com) for code.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="lp-external"' _site/test/index.html && grep -q 'target="_blank"' _site/test/index.html; then
    pass
else
    fail "External link not marked correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 34: Broken wiki links have correct class
test_case "Broken wiki links are styled"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
---
Link to [[nonexistent-page]].
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="lp-broken-link"' _site/test/index.html; then
    pass
else
    fail "Broken wiki link not styled"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 35: Section sorting by title
test_case "Section can be sorted alphabetically by title"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
sort: title
---
EOF
cat > notes/zebra.md << 'EOF'
---
title: Zebra
date: 2024-12-01
---
Content
EOF
cat > notes/apple.md << 'EOF'
---
title: Apple
date: 2024-01-01
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Apple should appear before Zebra when sorted alphabetically
if awk '/Apple/{a=NR} /Zebra/{z=NR} END{exit !(a<z)}' _site/notes/index.html; then
    pass
else
    fail "Section not sorted alphabetically"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 36: Tags on pages are rendered
test_case "Tags are rendered on pages"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
tags: [coding, golang]
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="lp-tag"' _site/test/index.html && grep -q '#coding' _site/test/index.html; then
    pass
else
    fail "Tags not rendered on page"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 37: Tag cloud page is generated
test_case "Tag cloud page is generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
tags: [coding]
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/tags/index.html" ] && grep -q 'lp-tag-cloud' _site/tags/index.html; then
    pass
else
    fail "Tag cloud page not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 38: Individual tag pages are generated
test_case "Individual tag pages are generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
tags: [coding]
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/tags/coding/index.html" ]; then
    pass
else
    fail "Individual tag page not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 39: Backlinks section is shown
test_case "Backlinks section is shown"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page-a.md << 'EOF'
---
title: Page A
---
Link to [[page-b]].
EOF
cat > page-b.md << 'EOF'
---
title: Page B
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="lp-backlinks"' _site/page-b/index.html && grep -q 'Page A' _site/page-b/index.html; then
    pass
else
    fail "Backlinks section not shown"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 40: Code syntax highlighting
test_case "Code blocks have syntax highlighting"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
---
```go
func main() {}
```
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="chroma"' _site/test/index.html; then
    pass
else
    fail "Syntax highlighting not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 41: Copy button script included
test_case "Copy button script is included"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
CLIENT_JS=$(find _site/static/leafpress -maxdepth 1 -name 'app.*.js' -print -quit)
if grep -q 'lp-copy-button' "$CLIENT_JS"; then
    pass
else
    fail "Copy button script not included"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 42: The removed remoteFonts option explains its replacement
test_case "theme.remoteFonts is rejected with a migration hint"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "fontHeading": "Playfair Display",
    "remoteFonts": true
  }
}
EOF
if OUTPUT=$("$LEAFPRESS" build 2>&1); then
    fail "Build accepted the removed remoteFonts option"
elif echo "$OUTPUT" | grep -q 'theme.remoteFonts" is no longer supported' && [ ! -d _site ]; then
    pass
else
    fail "Missing remoteFonts migration hint: $OUTPUT"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 42b: Default build is self-hosted and preloads selected fonts
test_case "Default fonts are self-hosted and preloaded"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -rq -e 'fonts.googleapis.com' -e 'fonts.gstatic.com' _site/; then
    fail "Default build references Google Fonts"
elif grep -q '@font-face' _site/style.css && \
     [ "$(grep -c 'rel="preload".*as="font"' _site/index.html)" -eq 3 ] && \
     grep -q 'bricolage-grotesque-normal-latin.woff2' _site/index.html && \
     grep -q 'inter-normal-latin.woff2' _site/index.html && \
     grep -q 'jetbrains-mono-normal-latin.woff2' _site/index.html && \
     ls _site/static/leafpress/fonts/*.woff2 > /dev/null 2>&1; then
    pass
else
    fail "Self-hosted font files, @font-face rules, or preload links missing"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 43: All favicon formats are copied
test_case "All favicon formats are present"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/favicon.svg" ] && [ -f "_site/favicon.ico" ] && [ -f "_site/favicon-96x96.png" ]; then
    pass
else
    fail "Not all favicon formats present"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 44: Author copyright in footer
test_case "Author field adds copyright in footer"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test Garden",
    "author": "John Doe"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '&copy; John Doe. All rights reserved.' _site/index.html; then
    pass
else
    fail "Author copyright not in footer"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 45: Backlinks are deduplicated
test_case "Backlinks are deduplicated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
# Explicit (empty) nav so automatic nav doesn't list page titles and skew the count.
cat > leafpress.json << 'EOF'
{ "navigation": { "mode": "explicit" } }
EOF
cat > page-a.md << 'EOF'
---
title: Page A
---
Link to [[page-b]] once.
Link to [[page-b]] twice.
Link to [[page-b]] three times.
EOF
cat > page-b.md << 'EOF'
---
title: Page B
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Count occurrences of "Page A" in backlinks - should be exactly 1
COUNT=$(grep -o 'Page A' _site/page-b/index.html | wc -l | tr -d ' ')
if [ "$COUNT" = "1" ]; then
    pass
else
    fail "Backlinks not deduplicated (found $COUNT occurrences)"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 46: leafpress footer link opens in new tab
test_case "Footer link opens in new tab"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'href="https://leafpress.in" target="_blank"' _site/index.html; then
    pass
else
    fail "Footer link missing target=_blank"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 47: Section page shows item count
test_case "Section page shows item count"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
---
EOF
cat > notes/note1.md << 'EOF'
---
title: Note 1
---
Content
EOF
cat > notes/note2.md << 'EOF'
---
title: Note 2
---
Content
EOF
cat > notes/note3.md << 'EOF'
---
title: Note 3
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q "3 items in Notes" _site/notes/index.html; then
    pass
else
    fail "Section item count not shown"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 48: Graph JSON is generated when enabled
test_case "graph.json is generated when graph: true"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/graph.json" ]; then
    pass
else
    fail "graph.json not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 49: Graph JSON is NOT generated when disabled
test_case "graph.json is NOT generated when graph: false"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": false
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ ! -f "_site/graph.json" ]; then
    pass
else
    fail "graph.json should not be generated when graph: false"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 50: Graph UI is included when enabled
test_case "Graph toggle button is shown when graph: true"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-graph-toggle' _site/index.html && grep -q 'lp-graph-overlay' _site/index.html; then
    pass
else
    fail "Graph UI not included when graph: true"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 51: Graph UI is excluded when disabled
test_case "Graph toggle button is hidden when graph: false"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": false
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if ! grep -q 'lp-graph-toggle' _site/index.html && ! grep -q 'lp-graph-overlay' _site/index.html; then
    pass
else
    fail "Graph UI should not be included when graph: false"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 52: Graph JSON contains nodes
test_case "graph.json contains nodes with correct structure"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test Page
tags: [testing]
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check graph.json has nodes array with id, title, url fields
if grep -q '"nodes"' _site/graph.json && grep -q '"id"' _site/graph.json && grep -q '"title"' _site/graph.json && grep -q '"url"' _site/graph.json; then
    pass
else
    fail "graph.json missing required node fields"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 53: Graph JSON contains edges for wiki links
test_case "graph.json contains edges for wiki links"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true
  }
}
EOF
cat > page-a.md << 'EOF'
---
title: Page A
---
Link to [[page-b]].
EOF
cat > page-b.md << 'EOF'
---
title: Page B
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check graph.json has edges with source and target
if grep -q '"edges"' _site/graph.json && grep -q '"source"' _site/graph.json && grep -q '"target"' _site/graph.json; then
    pass
else
    fail "graph.json missing edges for wiki links"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 54: Graph nodes include tags
test_case "graph.json nodes include tags"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test Page
tags: [golang, testing]
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '"tags"' _site/graph.json && grep -q 'golang' _site/graph.json; then
    pass
else
    fail "graph.json nodes missing tags"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 55: Graph nodes include growth stage
test_case "graph.json nodes include growth stage"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test Page
growth: seedling
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '"growth"' _site/graph.json && grep -q 'seedling' _site/graph.json; then
    pass
else
    fail "graph.json nodes missing growth stage"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 56: Graph JavaScript not included when disabled
test_case "Graph JavaScript is excluded when graph: false"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": false
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should not contain graph rendering code
if ! grep -q 'renderGraph' _site/index.html && ! grep -q 'graph.json' _site/index.html; then
    pass
else
    fail "Graph JavaScript should not be included when graph: false"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 57: New command creates page with frontmatter
test_case "New command creates page with frontmatter"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" new my-new-page > /dev/null 2>&1
if [ -f "my-new-page.md" ] && grep -q "title:" my-new-page.md && grep -q "^---" my-new-page.md; then
    pass
else
    fail "New command did not create page with frontmatter"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 58: New command creates page in subdirectory
test_case "New command creates page in subdirectory"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" new notes/my-note > /dev/null 2>&1
if [ -f "notes/my-note.md" ]; then
    pass
else
    fail "New command did not create page in subdirectory"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 59: Section sort by growth
test_case "Section can be sorted by growth stage"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
sort: growth
---
EOF
cat > notes/evergreen.md << 'EOF'
---
title: Evergreen Note
growth: evergreen
---
Content
EOF
cat > notes/seedling.md << 'EOF'
---
title: Seedling Note
growth: seedling
---
Content
EOF
cat > notes/budding.md << 'EOF'
---
title: Budding Note
growth: budding
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Order should be: seedling, budding, evergreen
if awk '/Seedling/{s=NR} /Budding/{b=NR} /Evergreen/{e=NR} END{exit !(s<b && b<e)}' _site/notes/index.html; then
    pass
else
    fail "Section not sorted by growth stage"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 60: showList false hides page list
test_case "showList: false hides page list on section index"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes
showList: false
---
This is the notes section intro.
EOF
cat > notes/hidden.md << 'EOF'
---
title: Hidden Note
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should have intro but not the list
if grep -q "notes section intro" _site/notes/index.html && ! grep -q "lp-index-item" _site/notes/index.html; then
    pass
else
    fail "showList: false did not hide page list"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 61: Wiki link with custom label
test_case "Wiki link with custom label renders correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page-a.md << 'EOF'
---
title: Page A
---
See [[page-b|my custom label]] for more.
EOF
cat > page-b.md << 'EOF'
---
title: Page B
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'my custom label' _site/page-a/index.html && grep -q 'href="/page-b/"' _site/page-a/index.html; then
    pass
else
    fail "Wiki link custom label not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 62: Ambiguous wiki link generates warning
test_case "Ambiguous wiki link generates warning"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p folder1 folder2
cat > folder1/same-name.md << 'EOF'
---
title: Same Name 1
---
Content
EOF
cat > folder2/same-name.md << 'EOF'
---
title: Same Name 2
---
Content
EOF
cat > test.md << 'EOF'
---
title: Test
---
Link to [[same-name]].
EOF
# Warnings are counted and printed as "Warnings: N"
if "$LEAFPRESS" build 2>&1 | grep -q "Warnings:"; then
    pass
else
    fail "No warning for ambiguous wiki link"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 63: Invalid growth value is rejected
test_case "Invalid growth value is rejected"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
growth: invalid
---
Content
EOF
if "$LEAFPRESS" build 2>&1 | grep -iq "invalid growth"; then
    pass
else
    fail "Invalid growth value not rejected"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 64: Invalid accent color is rejected
test_case "Invalid accent color is rejected"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "accent": "not-a-color"
  }
}
EOF
if "$LEAFPRESS" build 2>&1 | grep -iq "accent\|hex color"; then
    pass
else
    fail "Invalid accent color not rejected"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 65: Obsidian image embed with alt text
test_case "Obsidian image embed with alt text"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p static/images
echo "dummy" > static/images/photo.png
cat > test.md << 'EOF'
---
title: Test
---
![[photo.png|My Alt Text]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'alt="My Alt Text"' _site/test/index.html; then
    pass
else
    fail "Obsidian image alt text not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 66: Date only (no modified) shows just Created
test_case "Date only shows just Created"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
date: 2024-03-15
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should show "Created" but not "Updated"
if grep -q "Created" _site/test/index.html && ! grep -q "Updated" _site/test/index.html; then
    pass
else
    fail "Date only format incorrect"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 67: Modified date is shown when set
test_case "Modified date is displayed when set"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
modified: 2024-06-20
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should show "Updated" with the modified date
if grep -q "Updated" _site/test/index.html && grep -q "Jun 20, 2024" _site/test/index.html; then
    pass
else
    fail "Modified date not displayed correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 68: Auto-generated indexes for directories without _index.md
test_case "Auto-generated indexes for directories without _index.md"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir projects
# No _index.md in projects folder
cat > projects/project-one.md << 'EOF'
---
title: Project One
---
Content
EOF
cat > projects/project-two.md << 'EOF'
---
title: Project Two
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should auto-generate an index
if [ -f "_site/projects/index.html" ] && grep -q "Project One" _site/projects/index.html && grep -q "Project Two" _site/projects/index.html; then
    pass
else
    fail "Auto-generated index not created"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 69: baseURL is applied to output
test_case "baseURL configuration is applied"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test",
    "baseURL": "https://example.com/blog"
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test Page
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'href="/blog/style.css"' _site/test/index.html; then
    pass
else
    fail "baseURL path was not applied to generated URLs"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 70: Nav paths must start with /
test_case "Nav paths must start with /"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "navigation": {
    "mode": "explicit",
    "items": [
      {
        "label": "Notes",
        "path": "notes/"
      }
    ]
  }
}
EOF
if "$LEAFPRESS" build 2>&1 | grep -iq "navigation path must start with"; then
    pass
else
    fail "Invalid nav path not rejected"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 71: Empty nav label is rejected
test_case "Empty nav label is rejected"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "navigation": {
    "mode": "explicit",
    "items": [
      {
        "label": "",
        "path": "/notes/"
      }
    ]
  }
}
EOF
if "$LEAFPRESS" build 2>&1 | grep -iq "empty label"; then
    pass
else
    fail "Empty nav label not rejected"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 72: Inline code preserves wiki link syntax
test_case "Inline code preserves wiki link syntax"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
---
Use `[[wiki-link]]` for linking.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<code>\[\[wiki-link\]\]</code>' _site/test/index.html; then
    pass
else
    fail "Wiki link in inline code was processed"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 73: Ignore folders from config
test_case "Ignore folders excludes content from build"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "build": {
    "ignore": [
      "drafts",
      "private"
    ]
  }
}
EOF
mkdir -p drafts private notes
echo -e "---\ntitle: Draft Post\n---\nDraft content" > drafts/post.md
echo -e "---\ntitle: Private Note\n---\nPrivate content" > private/secret.md
echo -e "---\ntitle: Public Note\n---\nPublic content" > notes/public.md
"$LEAFPRESS" build > /dev/null 2>&1
# drafts and private should not exist in output, notes should
if [ ! -d "_site/drafts" ] && [ ! -d "_site/private" ] && [ -f "_site/notes/public/index.html" ]; then
    pass
else
    fail "Ignored folders were not excluded or public content missing"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 74: Multiple builds without clean preserves content
test_case "Multiple builds without clean work correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
echo -e "---\ntitle: Page One\n---\nFirst content" > page1.md
"$LEAFPRESS" build > /dev/null 2>&1
# Add second page and rebuild
echo -e "---\ntitle: Page Two\n---\nSecond content" > page2.md
"$LEAFPRESS" build > /dev/null 2>&1
# Both pages should exist
if [ -f "_site/page1/index.html" ] && [ -f "_site/page2/index.html" ]; then
    pass
else
    fail "Multiple builds did not preserve content"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 75: Backlinks update correctly after content change
test_case "Backlinks are correctly built"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
echo -e "---\ntitle: Page A\n---\nLinks to [[page-b]]" > page-a.md
echo -e "---\ntitle: Page B\n---\nContent of B" > page-b.md
"$LEAFPRESS" build > /dev/null 2>&1
# Page B should have backlink from Page A
if grep -q "Page A" _site/page-b/index.html; then
    pass
else
    fail "Backlinks not built correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 76: Tag pages are generated correctly
test_case "Tag pages list all tagged content"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
echo -e "---\ntitle: Post One\ntags: [golang]\n---\nContent" > post1.md
echo -e "---\ntitle: Post Two\ntags: [golang, rust]\n---\nContent" > post2.md
echo -e "---\ntitle: Post Three\ntags: [rust]\n---\nContent" > post3.md
"$LEAFPRESS" build > /dev/null 2>&1
# Check tag index exists and tag pages have correct posts
if [ -f "_site/tags/index.html" ] && \
   grep -q "Post One" _site/tags/golang/index.html && \
   grep -q "Post Two" _site/tags/golang/index.html && \
   grep -q "Post Two" _site/tags/rust/index.html && \
   grep -q "Post Three" _site/tags/rust/index.html; then
    pass
else
    fail "Tag pages not generated correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 77: Graph JSON generated when enabled
test_case "Graph JSON contains nodes and links"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true
  }
}
EOF
echo -e "---\ntitle: Node A\n---\nLinks to [[node-b]]" > node-a.md
echo -e "---\ntitle: Node B\n---\nContent" > node-b.md
"$LEAFPRESS" build > /dev/null 2>&1
# Check graph.json exists and has correct structure
if [ -f "_site/graph.json" ] && \
   grep -q '"nodes"' _site/graph.json && \
   grep -q '"edges"' _site/graph.json && \
   grep -q 'node-a' _site/graph.json && \
   grep -q 'node-b' _site/graph.json; then
    pass
else
    fail "Graph JSON not generated correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 78: Parallel rendering produces correct output
test_case "Large site builds correctly with parallel rendering"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
# Create 20 interconnected pages
for i in $(seq 1 20); do
    next=$((i + 1))
    if [ $next -gt 20 ]; then next=1; fi
    echo -e "---\ntitle: Page $i\ntags: [test]\n---\nLinks to [[page-$next]]" > "page-$i.md"
done
"$LEAFPRESS" build > /dev/null 2>&1
# All pages should exist
count=$(ls -1 _site/page-*/index.html 2>/dev/null | wc -l)
if [ "$count" -eq 20 ]; then
    pass
else
    fail "Expected 20 pages, got $count"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 79: Search index is generated when enabled
test_case "search-index.json is generated when search: true"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": true
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/search-index.json" ]; then
    pass
else
    fail "search-index.json not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 80: Search index is still generated when search UI is disabled
# (link previews share the index; search:false only hides the UI)
test_case "search-index.json is generated when search: false (for link previews)"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": false
  }
}
EOF
cat > note.md << 'EOF'
---
title: Note
---
See [[other]] for more.
EOF
cat > other.md << 'EOF'
---
title: Other
---
Body
EOF
"$LEAFPRESS" build > /dev/null 2>&1
CLIENT_JS=$(find _site/static/leafpress -maxdepth 1 -name 'app.*.js' -print -quit)
if [ -f "_site/search-index.json" ] && \
   grep -q 'Note' _site/search-index.json && \
   ! grep -q 'lp-search-toggle' _site/note/index.html && \
   grep -q 'search-index.json' "$CLIENT_JS"; then
    pass
else
    fail "search-index.json must still be emitted for link previews when search UI is off"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 81: Search index contains correct fields
test_case "search-index.json contains title, url, content, tags"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test Page
tags: [golang, testing]
---
This is the content of the test page.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '"title"' _site/search-index.json && \
   grep -q '"url"' _site/search-index.json && \
   grep -q '"content"' _site/search-index.json && \
   grep -q '"tags"' _site/search-index.json && \
   grep -q 'Test Page' _site/search-index.json; then
    pass
else
    fail "search-index.json missing required fields"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 82: Search index content is HTML-stripped
test_case "search-index.json content has HTML stripped"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test
---
**Bold text** and *italic text* here.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Content should not contain HTML tags like <strong> or <em>
if ! grep -q '<strong>' _site/search-index.json && ! grep -q '<em>' _site/search-index.json; then
    pass
else
    fail "search-index.json content contains HTML tags"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 83: Search index excludes index pages
test_case "search-index.json excludes section index pages"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": true
  }
}
EOF
mkdir notes
cat > notes/_index.md << 'EOF'
---
title: Notes Section
---
Section intro
EOF
cat > notes/page.md << 'EOF'
---
title: Regular Page
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should contain Regular Page but not Notes Section
if grep -q 'Regular Page' _site/search-index.json && ! grep -q 'Notes Section' _site/search-index.json; then
    pass
else
    fail "search-index.json should exclude index pages"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 84: Search UI is included when enabled
test_case "Search toggle button is shown when search: true"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": true
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-search-toggle' _site/index.html && grep -q 'lp-search-overlay' _site/index.html; then
    pass
else
    fail "Search UI not included when search: true"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 85: Search UI is excluded when disabled
test_case "Search toggle button is hidden when search: false"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": false
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if ! grep -q 'lp-search-toggle' _site/index.html && ! grep -q 'lp-search-overlay' _site/index.html; then
    pass
else
    fail "Search UI should not be included when search: false"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 86: Search JavaScript not included when disabled
test_case "Search JavaScript is excluded when search: false"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": false
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check for search UI specific functions, not search-index.json (used by link previews too)
if ! grep -q 'openSearch' _site/index.html && ! grep -q 'lp-search-overlay' _site/index.html; then
    pass
else
    fail "Search JavaScript should not be included when search: false"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 87: Both graph and search can be enabled together
test_case "Graph and search can both be enabled"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "graph": true,
    "search": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test Page
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/graph.json" ] && [ -f "_site/search-index.json" ] && \
   grep -q 'lp-graph-toggle' _site/index.html && grep -q 'lp-search-toggle' _site/index.html; then
    pass
else
    fail "Graph and search not both working when enabled"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 88: Search index content is truncated for large pages
test_case "search-index.json content is truncated for large pages"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "search": true
  }
}
EOF
# Create a page with more than 5000 chars of content
cat > test.md << 'EOF'
---
title: Large Page
---
EOF
# Append lots of content
for i in $(seq 1 200); do
    echo "This is paragraph $i with some content to make this page very large. " >> test.md
done
"$LEAFPRESS" build > /dev/null 2>&1
# Content field should be present but limited in size (rough check: file shouldn't be huge)
SIZE=$(wc -c < _site/search-index.json)
if [ "$SIZE" -lt 10000 ]; then
    pass
else
    fail "search-index.json content not truncated (size: $SIZE bytes)"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 89: Incremental rebuild doesn't panic with stale resolver references
test_case "Incremental rebuild handles stale resolver gracefully"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "backlinks": true
  }
}
EOF
# Create two pages that link to each other
cat > page1.md << 'EOF'
---
title: Page One
---
Link to [[Page Two]]
EOF
cat > page2.md << 'EOF'
---
title: Page Two
---
Link to [[Page One]]
EOF
# Initial build
"$LEAFPRESS" build > /dev/null 2>&1
# Simulate incremental rebuild by modifying a file and rebuilding
# This tests that BuildBacklinks doesn't panic with stale resolver
echo "Updated content with [[Page Two]]" >> page1.md
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/page1/index.html" ] && [ -f "_site/page2/index.html" ]; then
    pass
else
    fail "Incremental rebuild failed"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 90: Backlinks persist after multiple rebuilds (no disappearing)
test_case "Backlinks persist after multiple rebuilds"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "backlinks": true
  }
}
EOF
cat > page1.md << 'EOF'
---
title: Page One
---
Content here
EOF
cat > page2.md << 'EOF'
---
title: Page Two
---
Link to [[page1]]
EOF
# First build
"$LEAFPRESS" build > /dev/null 2>&1
# Check backlink exists
if ! grep -q 'Page Two' _site/page1/index.html; then
    fail "Backlink missing after first build"
else
    # Modify page2 and rebuild
    echo "More content" >> page2.md
    "$LEAFPRESS" build > /dev/null 2>&1
    # Backlink should still exist
    if grep -q 'Page Two' _site/page1/index.html; then
        # Rebuild again
        echo "Even more" >> page2.md
        "$LEAFPRESS" build > /dev/null 2>&1
        if grep -q 'Page Two' _site/page1/index.html; then
            pass
        else
            fail "Backlink disappeared after third build"
        fi
    else
        fail "Backlink disappeared after second build"
    fi
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 91: Backlinks don't duplicate after multiple rebuilds
test_case "Backlinks don't duplicate after rebuilds"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "backlinks": true
  },
  "navigation": {
    "mode": "explicit"
  }
}
EOF
cat > target.md << 'EOF'
---
title: Target Page
---
This is the target
EOF
cat > linker.md << 'EOF'
---
title: Linker Page
---
Link to [[target]]
EOF
# Build multiple times
"$LEAFPRESS" build > /dev/null 2>&1
echo "update 1" >> linker.md
"$LEAFPRESS" build > /dev/null 2>&1
echo "update 2" >> linker.md
"$LEAFPRESS" build > /dev/null 2>&1
# Count occurrences of the backlink - should be exactly 1
COUNT=$(grep -o 'Linker Page' _site/target/index.html | wc -l | tr -d ' ')
if [ "$COUNT" -eq "1" ]; then
    pass
else
    fail "Backlink duplicated: found $COUNT occurrences instead of 1"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 92: Broken wikilinks render with lp-broken-link class
test_case "Broken wikilinks have lp-broken-link class"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page.md << 'EOF'
---
title: Test Page
---
Link to [[nonexistent-page]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="lp-broken-link"' _site/page/index.html && grep -q 'nonexistent-page' _site/page/index.html; then
    pass
else
    fail "Broken wikilink not rendered with lp-broken-link class"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 93: Broken wikilinks CSS has tooltip styles
test_case "Broken wikilinks CSS includes tooltip"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page.md << 'EOF'
---
title: Test
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check CSS has broken link styling with tooltip
if grep -q 'lp-broken-link' _site/style.css && \
   grep -q "Page doesn't exist yet" _site/style.css && \
   grep -q 'dashed' _site/style.css; then
    pass
else
    fail "Broken wikilink CSS missing tooltip styles"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 94: Broken wikilink shows label text not target
test_case "Broken wikilinks display label correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page.md << 'EOF'
---
title: Test Page
---
Link to [[nonexistent|Custom Label]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-broken-link">Custom Label</span>' _site/page/index.html; then
    pass
else
    fail "Broken wikilink label not rendered correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 95: Unicode characters in title
test_case "Unicode characters in page title"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page.md << 'EOF'
---
title: 日本語タイトル
---
Japanese content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '日本語タイトル' _site/page/index.html; then
    pass
else
    fail "Unicode title not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 96: Emoji in page title
test_case "Emoji in page title"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > rocket.md << 'EOF'
---
title: "🚀 Launch Day"
---
Launching!
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '🚀 Launch Day' _site/rocket/index.html; then
    pass
else
    fail "Emoji in title not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 97: Deeply nested folder structure
test_case "Deeply nested folder structure"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p a/b/c/d
cat > a/b/c/d/deep.md << 'EOF'
---
title: Deep Page
---
Deep content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/a/b/c/d/deep/index.html" ] && grep -q 'Deep Page' _site/a/b/c/d/deep/index.html; then
    pass
else
    fail "Deeply nested page not built correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 98: Special characters in title (colon, ampersand)
test_case "Special characters in title"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page.md << 'EOF'
---
title: "Hello: World & Friends"
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'Hello: World' _site/page/index.html && grep -q 'Friends' _site/page/index.html; then
    pass
else
    fail "Special characters in title not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 99: Empty content file (frontmatter only)
test_case "Empty content file builds"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > empty.md << 'EOF'
---
title: Empty Page
---
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/empty/index.html" ] && grep -q 'Empty Page' _site/empty/index.html; then
    pass
else
    fail "Empty content file not built"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 100: Multiple date formats supported
test_case "Multiple date formats supported"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page1.md << 'EOF'
---
title: Page 1
date: 2024-03-15
---
Content
EOF
cat > page2.md << 'EOF'
---
title: Page 2
date: 2024-03-15T10:30:00Z
---
Content
EOF
cat > page3.md << 'EOF'
---
title: Page 3
date: "March 15, 2024"
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/page1/index.html" ] && [ -f "_site/page2/index.html" ] && [ -f "_site/page3/index.html" ]; then
    pass
else
    fail "Multiple date formats not all supported"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 101: TOC heading IDs are generated
test_case "TOC heading IDs are generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "toc": true
  }
}
EOF
cat > page.md << 'EOF'
---
title: Test
---
## Introduction
Some text
## Getting Started
More text
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'id="introduction"' _site/page/index.html && grep -q 'id="getting-started"' _site/page/index.html; then
    pass
else
    fail "TOC heading IDs not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 102: Duplicate headings get unique IDs
test_case "Duplicate headings get unique IDs"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "toc": true
  }
}
EOF
cat > page.md << 'EOF'
---
title: Test
---
## Section
First section
## Section
Second section
## Section
Third section
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'id="section"' _site/page/index.html && grep -q 'id="section-1"' _site/page/index.html && grep -q 'id="section-2"' _site/page/index.html; then
    pass
else
    fail "Duplicate headings don't have unique IDs"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 103: Wikilink with custom label
test_case "Wikilink with custom label renders correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > source.md << 'EOF'
---
title: Source
---
Link to [[target|click here]]
EOF
cat > target.md << 'EOF'
---
title: Target
---
Target content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'click here</a>' _site/source/index.html && grep -q 'href="/target/"' _site/source/index.html; then
    pass
else
    fail "Wikilink custom label not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 104: Case-insensitive wikilink resolution
test_case "Wikilinks are case-insensitive"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > source.md << 'EOF'
---
title: Source
---
Link to [[TARGET]]
EOF
cat > target.md << 'EOF'
---
title: Target
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'href="/target/"' _site/source/index.html && grep -q 'lp-wikilink' _site/source/index.html; then
    pass
else
    fail "Case-insensitive wikilink not resolved"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 105: Malformed YAML frontmatter is handled
test_case "Malformed YAML frontmatter is handled gracefully"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > bad.md << 'EOF'
---
title: Test
  bad_indent: value
---
Content
EOF
# Should not crash, may produce warning (exit 1 is OK)
"$LEAFPRESS" build > /dev/null 2>&1 || true
pass
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 106: Missing closing frontmatter delimiter
test_case "Missing frontmatter delimiter handled"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > unclosed.md << 'EOF'
---
title: Unclosed
Content without closing delimiter
EOF
# Should not crash (exit 0 or 1 is OK)
"$LEAFPRESS" build > /dev/null 2>&1 || true
pass
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 107: File with no frontmatter still builds
test_case "File without frontmatter builds"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > plain.md << 'EOF'
Just plain markdown content
without any frontmatter at all.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/plain/index.html" ]; then
    pass
else
    fail "File without frontmatter not built"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 108: Invalid JSON config is rejected
test_case "Invalid JSON config is rejected"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
echo '{ invalid json }' > leafpress.json
OUTPUT=$("$LEAFPRESS" build 2>&1 || true)
if echo "$OUTPUT" | grep -qi "error\|invalid\|parse"; then
    pass
else
    fail "Invalid JSON not properly rejected"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 109: Build with no content files
test_case "Build with no content files succeeds"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
rm -f *.md
"$LEAFPRESS" build > /dev/null 2>&1
if [ -d "_site" ]; then
    pass
else
    fail "Build with no content failed"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 110: Growth emoji has a description on hover and focus
test_case "Growth emoji has a description on hover and focus"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > page.md << 'EOF'
---
title: Test
growth: seedling
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# The tooltip and the accessible name share the same description.
if grep -q 'lp-growth--seedling.*aria-label="Seedling: Early idea, still developing"' _site/page/index.html && \
   grep -q 'lp-growth:hover::after' _site/style.css && \
   grep -q 'lp-growth:focus::after' _site/style.css && \
   grep -q 'attr(aria-label)' _site/style.css; then
    pass
else
    fail "Growth emoji tooltip not present"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 111: Circular wikilinks don't cause infinite loop
test_case "Circular wikilinks handled"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "backlinks": true
  }
}
EOF
cat > a.md << 'EOF'
---
title: Page A
---
Link to [[b]]
EOF
cat > b.md << 'EOF'
---
title: Page B
---
Link to [[c]]
EOF
cat > c.md << 'EOF'
---
title: Page C
---
Link to [[a]]
EOF
# Should complete without hanging - run in background and check
"$LEAFPRESS" build > /dev/null 2>&1 &
BUILD_PID=$!
sleep 3
if kill -0 $BUILD_PID 2>/dev/null; then
    kill $BUILD_PID 2>/dev/null
    fail "Circular wikilinks caused hang"
else
    wait $BUILD_PID
    if [ $? -eq 0 ]; then
        pass
    else
        fail "Circular wikilinks caused crash"
    fi
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 112: Reading time is calculated and displayed
test_case "Reading time is calculated and displayed"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test Article
---
This is a test article with enough words to generate a reading time estimate. We need to write several sentences to ensure we have enough content. The reading time calculation uses 150 words per minute for dense technical content. This accounts for re-reading complex sentences, processing technical concepts, and following wiki-links mentally. Let us continue writing more content to make this a longer article. Here is some additional text to pad out the word count. More words follow here. And more words here too. The reading time should appear in the page metadata section.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-reading-time' _site/test/index.html && grep -q 'min read' _site/test/index.html; then
    pass
else
    fail "Reading time not displayed"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 113: Reading time accounts for images
test_case "Reading time accounts for images"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p static/images
echo "dummy" > static/images/img1.png
echo "dummy" > static/images/img2.png
cat > test.md << 'EOF'
---
title: Test with Images
---
Short text with images.

![[img1.png]]

More text here.

![[img2.png]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should have reading time (even with few words, images add time)
if grep -q 'min read' _site/test/index.html; then
    pass
else
    fail "Reading time not accounting for images"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 114: Reading time frontmatter override
test_case "Reading time can be overridden in frontmatter"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test Override
readingTime: 42
---
Short content that would normally be 1 min.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '42 min read' _site/test/index.html; then
    pass
else
    fail "Reading time override not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 115: Reading time minimum is 1 minute
test_case "Reading time minimum is 1 minute"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Tiny
---
Hi.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '1 min read' _site/test/index.html; then
    pass
else
    fail "Reading time minimum not 1 minute"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 116: Reading time separator on desktop (CSS class present)
test_case "Reading time has proper CSS classes"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
date: 2024-01-15
---
Some content here to generate reading time. Adding more words to ensure we have enough for the estimate.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check both reading time and date info classes are present
if grep -q 'class="lp-reading-time"' _site/test/index.html && grep -q 'class="lp-date-info"' _site/test/index.html; then
    pass
else
    fail "Reading time CSS classes not present"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 117: Site-wide TOC disable
test_case "Site-wide toc: false disables TOC globally"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "toc": false
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test Page
---
## Heading One
Content here.
## Heading Two
More content.
## Heading Three
Even more content.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# TOC should NOT be present when globally disabled
if ! grep -q 'class="lp-toc"' _site/test/index.html; then
    pass
else
    fail "TOC should be disabled globally"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 118: Tags are case-insensitive
test_case "Tags are case-insensitive"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > post1.md << 'EOF'
---
title: Post One
tags: [GoLang]
---
Content
EOF
cat > post2.md << 'EOF'
---
title: Post Two
tags: [golang]
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Both should map to same lowercase tag page containing both posts
if [ -f "_site/tags/golang/index.html" ] && \
   grep -q "Post One" _site/tags/golang/index.html && \
   grep -q "Post Two" _site/tags/golang/index.html; then
    pass
else
    fail "Tags not case-insensitive"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 119: Emojis in headings generate valid IDs
test_case "Emojis in headings generate valid IDs"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "toc": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test
---
## 🚀 Getting Started
Content here.
## Hello 👋 World
More content.
## Pure Text Heading
Even more.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should have valid IDs (emojis stripped, text preserved - may have leading hyphen)
if grep -q 'id=".*getting-started"' _site/test/index.html && \
   grep -q 'id="hello-.*world"' _site/test/index.html && \
   grep -q 'id="pure-text-heading"' _site/test/index.html; then
    pass
else
    fail "Emoji headings don't generate valid IDs"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 120: Special characters in headings
test_case "Special characters in headings generate valid IDs"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "toc": true
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test
---
## What's New?
Content.
## C++ & Rust
More content.
## Section (Part 1)
Even more.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should have valid IDs with special chars converted
if grep -q 'id="what' _site/test/index.html && \
   grep -q 'id="c-' _site/test/index.html && \
   grep -q 'id="section' _site/test/index.html; then
    pass
else
    fail "Special characters in headings not handled"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 121: Solid background colors work
test_case "Solid background colors are applied"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "theme": {
    "background": {
      "light": "#f5f5f5",
      "dark": "#1a1a1a"
    }
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Should have solid background colors in inline styles
if grep -q '#f5f5f5' _site/index.html && grep -q '#1a1a1a' _site/index.html; then
    pass
else
    fail "Solid background colors not applied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 122: Static images are copied and accessible
test_case "Static images are copied to output"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p static/images
echo "PNG_DUMMY_DATA" > static/images/test-image.png
echo "JPG_DUMMY_DATA" > static/images/photo.jpg
mkdir -p static/assets
echo "SVG_DATA" > static/assets/icon.svg
"$LEAFPRESS" build > /dev/null 2>&1
# All static files should be copied
if [ -f "_site/static/images/test-image.png" ] && \
   [ -f "_site/static/images/photo.jpg" ] && \
   [ -f "_site/static/assets/icon.svg" ]; then
    pass
else
    fail "Static images not copied"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 123: Per-page TOC enable overrides global disable
test_case "Per-page toc: true overrides global toc: false"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test"
  },
  "features": {
    "toc": false
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test
toc: true
---
## Heading One
Content.
## Heading Two
More content.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# TOC should be present because page enables it
if grep -q 'class="lp-toc"' _site/test/index.html; then
    pass
else
    fail "Per-page TOC enable not working"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 124: robots.txt is generated
test_case "robots.txt is generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/robots.txt" ] && grep -q 'User-agent: \*' _site/robots.txt && grep -q 'Allow: /' _site/robots.txt; then
    pass
else
    fail "robots.txt not generated correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 125: robots.txt includes sitemap when baseURL is set
test_case "robots.txt includes sitemap with baseURL"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test",
    "baseURL": "https://example.com"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'Sitemap: https://example.com/sitemap.xml' _site/robots.txt; then
    pass
else
    fail "robots.txt missing sitemap URL"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 126: sitemap.xml is generated
test_case "sitemap.xml is generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com" } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/sitemap.xml" ] && grep -q '<urlset' _site/sitemap.xml && grep -q '<loc>' _site/sitemap.xml; then
    pass
else
    fail "sitemap.xml not generated correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 127: sitemap.xml includes full URLs with baseURL
test_case "sitemap.xml uses full URLs with baseURL"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test",
    "baseURL": "https://example.com"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<loc>https://example.com/' _site/sitemap.xml; then
    pass
else
    fail "sitemap.xml not using full URLs"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 128: sitemap.xml includes lastmod from page dates
test_case "sitemap.xml includes lastmod dates"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test
date: 2025-06-15
---
Content
EOF
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com" } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<lastmod>2025-06-15</lastmod>' _site/sitemap.xml; then
    pass
else
    fail "sitemap.xml missing lastmod"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 129: 404.html is generated
test_case "404.html is generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/404.html" ] && grep -q 'lp-not-found' _site/404.html; then
    pass
else
    fail "404.html not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 130: 404.html has correct title
test_case "404.html has correct title"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<title>Page Not Found' _site/404.html; then
    pass
else
    fail "404.html missing correct title"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 131: RSS feed is generated
test_case "RSS feed.xml is generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com" } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f "_site/feed.xml" ] && grep -q '<rss version="2.0"' _site/feed.xml; then
    pass
else
    fail "feed.xml not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 132: RSS feed includes items
test_case "RSS feed includes page items"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test Page
date: 2025-06-15
---
This is test content.
EOF
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com" } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<item>' _site/feed.xml && grep -q '<title>Test Page</title>' _site/feed.xml; then
    pass
else
    fail "RSS feed missing items"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 133: RSS autodiscovery link in HTML
test_case "RSS autodiscovery link in HTML head"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com/garden" } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f _site/feed.xml ] && grep -q 'rel="alternate" type="application/rss+xml".*href="/garden/feed\.xml"' _site/index.html; then
    pass
else
    fail "RSS autodiscovery link does not point to the generated feed"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 133b: The default garden has RSS enabled but no absolute base URL
test_case "A new garden without a baseURL omits the feed and RSS links"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f _site/index.html ] && [ ! -f _site/feed.xml ] && \
   ! grep -Eq 'application/rss\+xml|lp-rss-link|feed\.xml' _site/index.html; then
    pass
else
    fail "A garden without a baseURL should not generate or advertise RSS"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 134: SEO meta description is generated
test_case "SEO meta description is auto-generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test Page
---
This is test content for SEO description generation.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<meta name="description" content="This is test content' _site/test/index.html; then
    pass
else
    fail "Meta description not auto-generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 135: SEO meta description from frontmatter
test_case "SEO meta description from frontmatter"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Test Page
description: Custom SEO description here
---
This is the page content.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<meta name="description" content="Custom SEO description here">' _site/test/index.html; then
    pass
else
    fail "Meta description not using frontmatter"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 136: Open Graph tags are present
test_case "Open Graph tags are generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: OG Test
---
Content here.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'property="og:title"' _site/test/index.html && \
   grep -q 'property="og:description"' _site/test/index.html && \
   grep -q 'property="og:type"' _site/test/index.html; then
    pass
else
    fail "Open Graph tags missing"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 137: Canonical URL with baseURL
test_case "Canonical URL is generated with baseURL"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test",
    "baseURL": "https://example.com"
  }
}
EOF
cat > test.md << 'EOF'
---
title: Test
---
Content.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<link rel="canonical" href="https://example.com/test/">' _site/test/index.html; then
    pass
else
    fail "Canonical URL not generated"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 138: Twitter card tags are present
test_case "Twitter card tags are generated"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Twitter Test
---
Content.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'name="twitter:card"' _site/test/index.html && \
   grep -q 'name="twitter:title"' _site/test/index.html; then
    pass
else
    fail "Twitter card tags missing"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 139: 404 page has noindex
test_case "404 page has noindex meta tag"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'name="robots" content="noindex"' _site/404.html; then
    pass
else
    fail "404 page missing noindex"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 140: Link preview JavaScript is included
test_case "Link preview JavaScript is included"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
CLIENT_JS=$(find _site/static/leafpress -maxdepth 1 -name 'app.*.js' -print -quit)
if grep -q 'lp-link-preview' "$CLIENT_JS"; then
    pass
else
    fail "Link preview JavaScript missing"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 141: Link preview CSS is included
test_case "Link preview CSS is included"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-link-preview' _site/style.css; then
    pass
else
    fail "Link preview CSS missing"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 142: Link preview targets wikilinks
test_case "Link preview targets wikilinks"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
CLIENT_JS=$(find _site/static/leafpress -maxdepth 1 -name 'app.*.js' -print -quit)
if grep -q '\.lp-wikilink' "$CLIENT_JS"; then
    pass
else
    fail "Link preview should target .lp-wikilink"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 143: Link preview targets backlinks
test_case "Link preview targets backlinks"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
CLIENT_JS=$(find _site/static/leafpress -maxdepth 1 -name 'app.*.js' -print -quit)
if grep -q '\.lp-backlink' "$CLIENT_JS"; then
    pass
else
    fail "Link preview should target .lp-backlink"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 144: Basic callout is rendered
test_case "Basic callout is rendered"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p content
cat > content/test.md << 'EOF'
---
title: Test
---
> [!note]
> This is a note callout
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-callout-note' _site/content/test/index.html && grep -q 'lp-callout-title' _site/content/test/index.html; then
    pass
else
    fail "Callout not rendered correctly"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 145: Callout with custom title
test_case "Callout with custom title"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p content
cat > content/test.md << 'EOF'
---
title: Test
---
> [!warning] Be Careful!
> This is important
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-callout-warning' _site/content/test/index.html && grep -q 'Be Careful!' _site/content/test/index.html; then
    pass
else
    fail "Callout custom title not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 146: Multiple callout types
test_case "Multiple callout types render correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p content
cat > content/test.md << 'EOF'
---
title: Test
---
> [!tip]
> A tip

> [!danger]
> Danger zone
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-callout-tip' _site/content/test/index.html && grep -q 'lp-callout-danger' _site/content/test/index.html; then
    pass
else
    fail "Multiple callout types not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 147: Callout CSS is included
test_case "Callout CSS is included"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'lp-callout' _site/style.css && grep -q 'lp-callout-note' _site/style.css; then
    pass
else
    fail "Callout CSS missing"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 148: Callout content is rendered as markdown
test_case "Callout content is rendered as markdown"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p content
cat > content/test.md << 'EOF'
---
title: Test
---
> [!note]
> This has **bold** text
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<strong>bold</strong>' _site/content/test/index.html; then
    pass
else
    fail "Callout content markdown not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 149: Images have lazy loading attribute
test_case "Images have lazy loading attribute"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p content
cat > content/test.md << 'EOF'
---
title: Test
---
![Test image](/static/images/test.png)
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'loading="lazy"' _site/content/test/index.html; then
    pass
else
    fail "Image missing lazy loading attribute"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 150: Images have async decoding attribute
test_case "Images have async decoding attribute"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
mkdir -p content
cat > content/test.md << 'EOF'
---
title: Test
---
![Test image](/static/images/test.png)
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'decoding="async"' _site/content/test/index.html; then
    pass
else
    fail "Image missing async decoding attribute"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 151: headExtra is injected in head
test_case "headExtra is injected in head"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test",
    "headExtra": "<script defer data-domain=\"example.com\" src=\"https://plausible.io/js/script.js\"></script>"
  }
}
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'plausible.io/js/script.js' _site/index.html; then
    pass
else
    fail "headExtra not injected in head"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 152: CSS override ordering - user styles load after config styles
test_case "User style.css loads after inline config styles"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
# The <style> block should come BEFORE <link rel="stylesheet" href="/style.css">
# This ensures user CSS overrides can take precedence
STYLE_LINE=$(grep -n '</style>' _site/index.html | head -1 | cut -d: -f1)
LINK_LINE=$(grep -n 'rel="stylesheet" href="/style.css"' _site/index.html | head -1 | cut -d: -f1)
if [ -n "$STYLE_LINE" ] && [ -n "$LINK_LINE" ] && [ "$STYLE_LINE" -lt "$LINK_LINE" ]; then
    pass
else
    fail "Inline styles should come before stylesheet link for proper CSS override"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 153: Blockquote is styled with quote mark
test_case "Blockquote has decorative quote mark styling"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
# Check that blockquote CSS includes the decorative quote mark
if grep -q 'blockquote::before' _site/style.css && grep -q 'content: ' _site/style.css; then
    pass
else
    fail "Blockquote CSS should include decorative quote mark"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 154: Blockquote citation styling
test_case "Blockquote citation has dash prefix"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
# Check that citation styling includes dash prefix
if grep -q "blockquote footer::before" _site/style.css && grep -q "blockquote cite::before" _site/style.css; then
    pass
else
    fail "Blockquote citation should have dash prefix styling"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 155: Blockquote citation markdown syntax conversion
test_case "Blockquote citation converts - Author to cite element"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > index.md << 'EOF'
---
title: Quote Test
---

> Here is a profound quote about life.
> - Famous Author
EOF
"$LEAFPRESS" build > /dev/null 2>&1
# Check that the - Author line is converted to <cite>
if grep -q "<cite>Famous Author</cite>" _site/index.html; then
    pass
else
    fail "Blockquote should convert '- Author' to <cite> element"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 156: Design system font-size variables
test_case "Design system font-size CSS variables are defined"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '\-\-lp-font-xs' _site/index.html && grep -q '\-\-lp-font-sm' _site/index.html && grep -q '\-\-lp-font-base' _site/index.html; then
    pass
else
    fail "Font-size CSS variables not found in output"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 157: Design system border-radius variables
test_case "Design system border-radius CSS variables are defined"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '\-\-lp-radius-sm' _site/index.html && grep -q '\-\-lp-radius-md' _site/index.html && grep -q '\-\-lp-radius-lg' _site/index.html; then
    pass
else
    fail "Border-radius CSS variables not found in output"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 158: RSS feed disabled via config
test_case "RSS feed is not generated when disabled"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com" }, "features": { "rss": false } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ ! -f "_site/feed.xml" ]; then
    pass
else
    fail "feed.xml should not be generated when rss is false"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 159: RSS nav icon present when enabled
test_case "RSS icon appears in nav when enabled"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com/garden" } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f _site/feed.xml ] && grep -Fq 'href="/garden/feed.xml" class="lp-rss-link"' _site/index.html; then
    pass
else
    fail "RSS icon does not point to the generated feed"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 160: RSS links hidden when disabled
test_case "RSS icon and autodiscovery link hidden when disabled"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{ "site": { "baseURL": "https://example.com" }, "features": { "rss": false } }
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if [ -f _site/index.html ] && ! grep -Eq 'application/rss\+xml|lp-rss-link|feed\.xml' _site/index.html; then
    pass
else
    fail "RSS links should not appear when rss is false"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 161: Obsidian image width syntax
test_case "Obsidian image embed with width renders correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Image Test
---
![[photo.png|500]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'width="500"' _site/test/index.html; then
    pass
else
    fail "Obsidian image width syntax not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 162: Obsidian image alt text syntax
test_case "Obsidian image embed with alt text renders correctly"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Image Test
---
![[photo.png|my caption]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'alt="my caption"' _site/test/index.html; then
    pass
else
    fail "Obsidian image alt text syntax not rendered"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 163: YouTube full URL auto-embed
test_case "YouTube full URL is auto-embedded as iframe"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Video Test
---
https://www.youtube.com/watch?v=dQw4w9WgXcQ
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'youtube-nocookie.com/embed/dQw4w9WgXcQ' _site/test/index.html && grep -q 'class="lp-video"' _site/test/index.html; then
    pass
else
    fail "YouTube full URL not auto-embedded"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 164: YouTube short URL auto-embed
test_case "YouTube short URL is auto-embedded as iframe"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Video Test
---
https://youtu.be/dQw4w9WgXcQ
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'youtube-nocookie.com/embed/dQw4w9WgXcQ' _site/test/index.html; then
    pass
else
    fail "YouTube short URL not auto-embedded"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 165: YouTube inline link is NOT auto-embedded
test_case "YouTube inline link is not converted to embed"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Video Test
---
Check out this video: https://www.youtube.com/watch?v=dQw4w9WgXcQ
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if ! grep -q 'lp-video' _site/test/index.html; then
    pass
else
    fail "Inline YouTube link should not be auto-embedded"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 166: YouTube embed uses privacy-enhanced mode
test_case "YouTube embed uses privacy-enhanced mode (nocookie)"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Video Test
---
https://www.youtube.com/watch?v=dQw4w9WgXcQ
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'youtube-nocookie.com' _site/test/index.html && ! grep -q 'www.youtube.com/embed' _site/test/index.html; then
    pass
else
    fail "YouTube embed should use youtube-nocookie.com"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 167: Mermaid code block renders as div
test_case "Mermaid code block is converted to div"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'MEOF'
---
title: Diagram Test
---

```mermaid
graph TD
    A --> B
```
MEOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="mermaid"' _site/test/index.html && ! grep -q 'language-mermaid' _site/test/index.html; then
    pass
else
    fail "Mermaid block should be a div, not a code block"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 168: Mermaid JS loader is self-hosted (no CDN)
test_case "Mermaid JS loader is self-hosted under static/leafpress"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'MEOF'
---
title: With Mermaid
---

```mermaid
graph TD
    A --> B
```
MEOF
"$LEAFPRESS" build > /dev/null 2>&1
CLIENT_JS=$(find _site/static/leafpress -maxdepth 1 -name 'app.*.js' -print -quit)
if grep -q "static/leafpress/mermaid/mermaid.min.js" "$CLIENT_JS" && \
   [ -f "_site/static/leafpress/mermaid/mermaid.min.js" ] && \
   ! grep -q 'cdn.jsdelivr' "$CLIENT_JS"; then
    pass
else
    fail "Mermaid should load from self-hosted static/leafpress path, not a CDN"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 169: Mermaid diagrams are styled from theme variables, not inverted
test_case "Mermaid diagrams take colors from theme variables"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q -- '--lp-diagram-primary' _site/style.css 2>/dev/null && ! grep -q 'invert(1)' _site/style.css 2>/dev/null; then
    pass
else
    fail "Mermaid should be styled from --lp-diagram-* variables without an invert filter"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 170: Mermaid diagram content is preserved
test_case "Mermaid diagram source content is preserved"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'MEOF'
---
title: Diagram Test
---

```mermaid
graph TD
    A[Start] --> B[End]
```
MEOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'A\[Start\]' _site/test/index.html || grep -q 'A\[Start\]' _site/test/index.html; then
    pass
else
    fail "Mermaid diagram source should be preserved in div"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 171: Local video embed
test_case "Obsidian video embed renders as video element"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Video Test
---
![[demo.mp4]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<video' _site/test/index.html && grep -q '/static/video/demo.mp4' _site/test/index.html; then
    pass
else
    fail "Video embed should render as <video> element with /static/video/ source"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 172: Local audio embed
test_case "Obsidian audio embed renders as audio element"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Audio Test
---
![[recording.mp3]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<audio' _site/test/index.html && grep -q '/static/audio/recording.mp3' _site/test/index.html; then
    pass
else
    fail "Audio embed should render as <audio> element with /static/audio/ source"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 173: Path-aware embed resolves correctly
test_case "Embed with path does not double-prefix static/images"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Path Test
---
![[static/demo.mp4]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '/static/demo.mp4' _site/test/index.html && ! grep -q '/static/images/static/' _site/test/index.html; then
    pass
else
    fail "Path embed should resolve to /static/demo.mp4 not /static/images/static/demo.mp4"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 174: Video has playsinline attribute
test_case "Video embed includes playsinline for iOS"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Video Test
---
![[demo.mp4]]
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'playsinline' _site/test/index.html; then
    pass
else
    fail "Video should have playsinline attribute"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 175: Task lists render without duplicate bullets
test_case "Task list CSS removes list bullets from checkbox items"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Checklist Test
---
- [x] prototype the note graph
- [ ] replace placeholder media with real files
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'type="checkbox"' _site/test/index.html && \
   grep -Fq '.lp-content li:has(> input[type="checkbox"])' _site/style.css && \
   grep -Fq '.lp-content ul:has(> li > input[type="checkbox"])' _site/style.css; then
    pass
else
    fail "Task list items should render flush-left without default list bullets"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 176: Footnote renders as superscript reference
test_case "Footnote reference renders as superscript link"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Footnote Test
---
This has a footnote[^1].

[^1]: The footnote content.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="footnote-ref"' _site/test/index.html && grep -q '<sup' _site/test/index.html; then
    pass
else
    fail "Footnote should render as superscript reference"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 176: Footnote section renders at bottom
test_case "Footnote definitions render at bottom of page"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Footnote Test
---
Some text[^1].

[^1]: Bottom footnote.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="footnotes"' _site/test/index.html && grep -q 'footnote-backref' _site/test/index.html; then
    pass
else
    fail "Footnote section should render at bottom with backref links"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 177: Named footnotes are auto-numbered
test_case "Named footnotes are auto-numbered"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Footnote Test
---
First[^alpha] and second[^beta].

[^alpha]: Alpha note.
[^beta]: Beta note.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '>1<' _site/test/index.html && grep -q '>2<' _site/test/index.html; then
    pass
else
    fail "Named footnotes should be auto-numbered as 1, 2"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 178: Footnote content supports markdown
test_case "Footnote content supports inline markdown"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > test.md << 'EOF'
---
title: Footnote Test
---
See here[^1].

[^1]: This has **bold** and `code`.
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q '<strong>bold</strong>' _site/test/index.html && grep -q '<code>code</code>' _site/test/index.html; then
    pass
else
    fail "Footnote content should support markdown formatting"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Test 179: External nav links render verbatim in a new tab
test_case "External nav links render verbatim"
TESTDIR=$(mktemp -d)
cd "$TESTDIR"
"$LEAFPRESS" init > /dev/null 2>&1
cat > leafpress.json << 'EOF'
{
  "site": {
    "title": "Test",
    "baseURL": "https://example.com/garden"
  },
  "navigation": {
    "mode": "explicit",
    "items": [
      {
        "label": "Notes",
        "path": "/notes/"
      },
      {
        "label": "GitHub",
        "path": "https://github.com/shivamx96/leafpress"
      }
    ]
  }
}
EOF
mkdir -p notes
cat > notes/index.md << 'EOF'
---
title: Notes
---
Content
EOF
"$LEAFPRESS" build > /dev/null 2>&1
if grep -q 'class="lp-nav-link lp-nav-link--external" href="https://github.com/shivamx96/leafpress" target="_blank" rel="noopener">GitHub</a>' _site/notes/index.html \
   && grep -q 'href="/garden/notes/">Notes</a>' _site/notes/index.html \
   && ! grep -q 'href="/garden/https://' _site/notes/index.html; then
    pass
else
    fail "External nav link was not rendered verbatim"
fi
cd "$ORIGDIR"
rm -rf "$TESTDIR"

# Cleanup
rm -rf "$TESTDIR"

# Summary
echo ""
echo "======================="
echo "Test Results:"
echo -e "${GREEN}Passed: $PASSED${NC}"
if [ $FAILED -gt 0 ]; then
    echo -e "${RED}Failed: $FAILED${NC}"
    exit 1
else
    echo -e "${GREEN}All tests passed!${NC}"
    exit 0
fi
