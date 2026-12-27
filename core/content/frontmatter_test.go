package content

import (
	"strings"
	"testing"
)

func TestParseFrontmatter_Basic(t *testing.T) {
	input := "---\ntitle: Hello World\ntags: [a, b]\n---\nBody content."
	fm, body, err := ParseFrontmatter(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fm.Title != "Hello World" {
		t.Errorf("Title = %q, want %q", fm.Title, "Hello World")
	}
	if len(fm.Tags) != 2 || fm.Tags[0] != "a" || fm.Tags[1] != "b" {
		t.Errorf("Tags = %v, want [a, b]", fm.Tags)
	}
	if body != "Body content." {
		t.Errorf("Body = %q, want %q", body, "Body content.")
	}
}

func TestParseFrontmatterUTF8BOM(t *testing.T) {
	fm, body, err := ParseFrontmatter("\uFEFF---\r\npublish: true\r\n---\r\nBody\uFEFF")
	if err != nil || fm.Publish == nil || !*fm.Publish || body != "Body\uFEFF" {
		t.Fatalf("frontmatter = %+v, body = %q, err = %v", fm, body, err)
	}
	_, body, err = ParseFrontmatter("\uFEFF# Heading")
	if err != nil || body != "# Heading" {
		t.Fatalf("plain Markdown = %q, err = %v", body, err)
	}
}

func TestParseFrontmatter_NoFrontmatter(t *testing.T) {
	input := "Just regular content."
	fm, body, err := ParseFrontmatter(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fm.Title != "" {
		t.Errorf("Title should be empty, got %q", fm.Title)
	}
	if body != input {
		t.Errorf("Body should be original content")
	}
}

func TestParseFrontmatter_LongLinesAreNotTruncated(t *testing.T) {
	longValue := strings.Repeat("x", 128*1024)
	tests := []struct {
		name  string
		input string
		check func(*testing.T, *Frontmatter, string)
	}{
		{
			name:  "frontmatter",
			input: "---\ndescription: " + longValue + "\n---\nBody",
			check: func(t *testing.T, fm *Frontmatter, body string) {
				if fm.Description != longValue {
					t.Fatalf("description length = %d, want %d", len(fm.Description), len(longValue))
				}
				if body != "Body" {
					t.Fatalf("body = %q, want Body", body)
				}
			},
		},
		{
			name:  "body",
			input: "---\ntitle: Long Body\n---\n" + longValue,
			check: func(t *testing.T, fm *Frontmatter, body string) {
				if fm.Title != "Long Body" {
					t.Fatalf("title = %q, want Long Body", fm.Title)
				}
				if body != longValue {
					t.Fatalf("body length = %d, want %d", len(body), len(longValue))
				}
			},
		},
		{
			name:  "without frontmatter",
			input: longValue,
			check: func(t *testing.T, fm *Frontmatter, body string) {
				if body != longValue {
					t.Fatalf("body length = %d, want %d", len(body), len(longValue))
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, body, err := ParseFrontmatter(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, fm, body)
		})
	}
}

func TestParseFrontmatter_Unclosed(t *testing.T) {
	input := "---\ntitle: Hello\nNo closing delimiter"
	_, _, err := ParseFrontmatter(input)
	if err == nil {
		t.Error("should return error for unclosed frontmatter")
	}
}

func TestParseFrontmatter_Draft(t *testing.T) {
	input := "---\ntitle: Draft Post\ndraft: true\n---\nContent."
	fm, _, err := ParseFrontmatter(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !fm.Draft {
		t.Error("Draft should be true")
	}
}

func TestParseFrontmatter_Growth(t *testing.T) {
	valid := []string{"seedling", "budding", "evergreen"}
	for _, g := range valid {
		input := "---\ntitle: Test\ngrowth: " + g + "\n---\nBody."
		fm, _, err := ParseFrontmatter(input)
		if err != nil {
			t.Errorf("growth %q should be valid, got error: %v", g, err)
		}
		if fm.Growth != g {
			t.Errorf("Growth = %q, want %q", fm.Growth, g)
		}
	}
}

func TestParseFrontmatter_InvalidGrowth(t *testing.T) {
	input := "---\ntitle: Test\ngrowth: invalid\n---\nBody."
	_, _, err := ParseFrontmatter(input)
	if err == nil {
		t.Error("invalid growth should return error")
	}
}

func TestParseFrontmatter_TOCOverride(t *testing.T) {
	input := "---\ntitle: Test\ntoc: false\n---\nBody."
	fm, _, err := ParseFrontmatter(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fm.TOC == nil || *fm.TOC != false {
		t.Error("TOC should be false")
	}
}

func TestParseFrontmatter_TOCNil(t *testing.T) {
	input := "---\ntitle: Test\n---\nBody."
	fm, _, err := ParseFrontmatter(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fm.TOC != nil {
		t.Error("TOC should be nil when not set")
	}
}

// --- Date helpers ---

func TestParseDate(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"ISO date", "2026-01-15", false},
		{"ISO datetime UTC", "2026-01-15T10:30:00Z", false},
		{"ISO datetime offset", "2026-01-15T10:30:00+05:30", false},
		{"datetime space", "2026-01-15 10:30:00", false},
		{"long month", "January 15, 2026", false},
		{"short month", "Jan 15, 2026", false},
		{"empty", "", false},
		{"invalid", "not-a-date", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseDate(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseDate(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
		})
	}
}

func TestGetCreatedDate_Priority(t *testing.T) {
	// date takes priority
	fm := &Frontmatter{Date: "2026-01-01", Created: "2026-02-02", CreatedAt: "2026-03-03"}
	if got := fm.GetCreatedDate(); got != "2026-01-01" {
		t.Errorf("got %q, want date field", got)
	}

	// created is fallback
	fm = &Frontmatter{Created: "2026-02-02", CreatedAt: "2026-03-03"}
	if got := fm.GetCreatedDate(); got != "2026-02-02" {
		t.Errorf("got %q, want created field", got)
	}

	// createdAt is last resort
	fm = &Frontmatter{CreatedAt: "2026-03-03"}
	if got := fm.GetCreatedDate(); got != "2026-03-03" {
		t.Errorf("got %q, want createdAt field", got)
	}

	// empty
	fm = &Frontmatter{}
	if got := fm.GetCreatedDate(); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestGetModifiedDate_Priority(t *testing.T) {
	fm := &Frontmatter{Modified: "2026-01-01", Updated: "2026-02-02", UpdatedAt: "2026-03-03"}
	if got := fm.GetModifiedDate(); got != "2026-01-01" {
		t.Errorf("got %q, want modified field", got)
	}

	fm = &Frontmatter{Updated: "2026-02-02", UpdatedAt: "2026-03-03"}
	if got := fm.GetModifiedDate(); got != "2026-02-02" {
		t.Errorf("got %q, want updated field", got)
	}

	fm = &Frontmatter{UpdatedAt: "2026-03-03"}
	if got := fm.GetModifiedDate(); got != "2026-03-03" {
		t.Errorf("got %q, want updatedAt field", got)
	}

	fm = &Frontmatter{}
	if got := fm.GetModifiedDate(); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestFrontmatterDelimiterPadding(t *testing.T) {
	for _, input := range []string{
		"--- \ndraft: true\n---\nBody",
		"---\ndraft: true\n--- \t\nBody",
		"\uFEFF---\t \r\ndraft: true\r\n--- \t\r\nBody",
	} {
		fm, body, err := ParseFrontmatter(input)
		if err != nil || !fm.Draft || body != "Body" {
			t.Fatalf("ParseFrontmatter(%q) = %+v, %q, %v", input, fm, body, err)
		}
	}
	if _, _, err := ParseFrontmatter("--- \ndraft: true\n----\n"); err == nil {
		t.Fatal("expected an unclosed frontmatter error")
	}
	for _, input := range []string{"    ---\n    code", "----\nBody", "--- text"} {
		if _, body, err := ParseFrontmatter(input); err != nil || body != input {
			t.Errorf("changed ordinary Markdown %q to %q, err=%v", input, body, err)
		}
	}
}

func TestMisplacedPublicationFrontmatter(t *testing.T) {
	for _, flags := range []string{"draft: true", "publish: false", "publish: true", "title: Example\n'draft': false", "{publish: false}"} {
		_, _, err := ParseFrontmatter("\uFEFF\r\n \t\r\n--- \t\r\n" + flags + "\r\n---\r\nBody")
		if err == nil || !strings.Contains(err.Error(), "line 3") {
			t.Errorf("misplaced %q: %v", flags, err)
		}
	}
	for _, block := range []string{
		"title: Weekly: review\ndraft: true\n---",
		"description: |\n  ```\n  x\n  ```\ntitle: a: b\ndraft: true\n---",
		"title: @home\ndescription: |\n  ~~~~\n  x\n  ~~~~\npublish: false\n---",
		"title: @home plan\npublish: false\n---",
		"draft: true\n",
		"draft: false\ndraft: true\n---",
		"title: [broken\n\"publish\": false\n---",
		"title: [broken\n'draft' : true\n---",
	} {
		if _, _, err := ParseFrontmatter("\n---\n" + block + "\nPrivate text"); err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("malformed misplaced block %q: %v", block, err)
		}
	}
	for _, md := range []string{
		"\n---\nText\n\ndraft: true",
		"\n---\n```yaml\ndraft: true\n```\n---",
		"\n---\n  ```yaml\ndraft: true\n  ```\n---",
		"\n---\n  ~~~~yaml\npublish: false\n  ~~~~\n---",
		"\n---\nexample: |\n  publish: false\ntitle: [broken\n---",
		"", "\n \t\n", "\n---\nNormal text", "\n---\nText\n---\nMore",
		"Intro\n\n---\ndraft: true\n---", "\n---\nexample: |\n  publish: false\n---",
		"\n```yaml\n---\npublish: false\n---\n```", "\n---\ntitle: Ordinary\n---",
	} {
		if _, body, err := ParseFrontmatter(md); err != nil || body != md {
			t.Errorf("ordinary Markdown %q became %q, err=%v", md, body, err)
		}
	}
}

func TestFrontmatterReadingTime(t *testing.T) {
	for _, value := range []string{"0", "-1", "1.5", "1.0", "many", "true"} {
		_, _, err := ParseFrontmatter("---\nreadingTime: " + value + "\n---\nBody")
		if err == nil || !strings.Contains(err.Error(), "readingTime must be a positive integer") {
			t.Errorf("%s: %v", value, err)
		}
	}
	for _, fields := range []string{"", "readingTime: null", "title: Note"} {
		fm, _, err := ParseFrontmatter("---\n" + fields + "\n---\nBody")
		if err != nil || fm.ReadingTime != nil {
			t.Errorf("automatic reading time: %+v, %v", fm, err)
		}
	}
	fm, _, err := ParseFrontmatter("---\nreadingTime: 7\n---\nBody")
	if err != nil || fm.ReadingTime == nil || *fm.ReadingTime != 7 {
		t.Errorf("reading time: %+v, %v", fm, err)
	}
}

func TestFrontmatterSort(t *testing.T) {
	for _, order := range []string{"", "date", "title", "growth"} {
		fm, _, err := ParseFrontmatter("---\nsort: " + order + "\n---\nIntro")
		if err != nil || fm.Sort != order {
			t.Errorf("sort %q: %+v, %v", order, fm, err)
		}
	}
	for _, order := range []string{"popularity", "Date", "123"} {
		_, _, err := ParseFrontmatter("---\nsort: " + order + "\n---\nIntro")
		if err == nil || !strings.Contains(err.Error(), "sort") || !strings.Contains(err.Error(), order) {
			t.Errorf("sort %q: %v", order, err)
		}
	}
}
