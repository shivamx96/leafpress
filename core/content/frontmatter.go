package content

import (
	"bufio"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"gopkg.in/yaml.v3"
)

// Frontmatter represents the YAML frontmatter of a page
type Frontmatter struct {
	Title       string   `yaml:"title"`
	Slug        string   `yaml:"slug"`        // URL name override; the folder still sets the section
	Description string   `yaml:"description"` // SEO meta description
	Date        string   `yaml:"date"`
	Tags        []string `yaml:"tags"`
	Draft       bool     `yaml:"draft"`
	Publish     *bool    `yaml:"publish"`
	Growth      string   `yaml:"growth"`
	Sort        string   `yaml:"sort"`     // For _index.md files
	TOC         *bool    `yaml:"toc"`      // Override site-wide TOC setting (nil = use site default)
	ShowList    *bool    `yaml:"showList"` // Show page list on section index (nil = true)
	Image       string   `yaml:"image"`    // OG image override for this page

	// Obsidian-compatible date aliases
	Created   string `yaml:"created"`   // Alias for date (creation date)
	CreatedAt string `yaml:"createdAt"` // Alias for date (creation date)
	Modified  string `yaml:"modified"`  // Last modified date
	Updated   string `yaml:"updated"`   // Alias for modified
	UpdatedAt string `yaml:"updatedAt"` // Alias for modified

	// Reading time override
	ReadingTime *int `yaml:"readingTime"` // Manual override for reading time in minutes
}

func isFrontmatterDelimiter(line string) bool {
	return strings.TrimRight(line, " \t") == "---"
}

// hasMisplacedPublicationFlags distinguishes a leading horizontal rule from
// an attempted publication block. A broken title or a duplicate key must
// not cause an otherwise obvious draft to become public.
func hasMisplacedPublicationFlags(block string, closed bool) bool {
	var flags struct {
		Draft   yaml.Node `yaml:"draft"`
		Publish yaml.Node `yaml:"publish"`
	}
	if err := yaml.Unmarshal([]byte(block), &flags); err == nil {
		return flags.Draft.Kind != 0 || flags.Publish.Kind != 0
	}
	// Skip code examples but keep looking after the closing fence. A
	// multiline YAML value can contain its own fenced snippet before a flag.
	if strings.Contains(block, "```") || strings.Contains(block, "~~~") {
		block, _ = protectMarkdownCode(goldmark.New(), block)
	}
	// Without a closing delimiter, a new paragraph may be ordinary prose.
	for line := range strings.SplitSeq(block, "\n") {
		if !closed && strings.TrimSpace(line) == "" {
			break
		}
		key, _, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimRight(key, " \t") {
		case "draft", "'draft'", `"draft"`, "publish", "'publish'", `"publish"`:
			return true
		}
	}
	return false
}

// ParseFrontmatter extracts frontmatter and content from markdown
func ParseFrontmatter(content string) (*Frontmatter, string, error) {
	// A UTF-8 byte-order mark precedes the delimiter, including on drafts.
	content = strings.TrimPrefix(content, "\uFEFF")
	scanner := bufio.NewScanner(strings.NewReader(content))
	// Scanner's default 64 KiB token limit otherwise truncates a long Markdown
	// line without the body collection loop noticing. The complete input is
	// already resident in memory, so allow a token as large as that input and
	// still check Scanner.Err at each termination point.
	scanner.Buffer(make([]byte, min(len(content)+1, bufio.MaxScanTokenSize)), len(content)+1)

	// Only the first line can open frontmatter. Look past initial blank
	// lines solely to diagnose a block that would lose publication flags.
	openingLine := 1
	for scanner.Scan() {
		if strings.Trim(scanner.Text(), " \t") != "" {
			break
		}
		openingLine++
	}
	if err := scanner.Err(); err != nil {
		return nil, "", fmt.Errorf("read first content line: %w", err)
	}
	if !isFrontmatterDelimiter(scanner.Text()) {
		return &Frontmatter{}, content, nil
	}

	// Read frontmatter lines
	var fmLines []string
	foundEnd := false
	for scanner.Scan() {
		line := scanner.Text()
		if isFrontmatterDelimiter(line) {
			foundEnd = true
			break
		}
		fmLines = append(fmLines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, "", fmt.Errorf("read frontmatter: %w", err)
	}

	fmContent := strings.Join(fmLines, "\n")
	if openingLine > 1 {
		if hasMisplacedPublicationFlags(fmContent, foundEnd) {
			return nil, "", fmt.Errorf("line %d: publication frontmatter must start on the first line; remove leading blank lines", openingLine)
		}
		return &Frontmatter{}, content, nil
	}
	if !foundEnd {
		return nil, "", fmt.Errorf("unclosed frontmatter: missing closing ---")
	}

	// Parse YAML
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(fmContent), &doc); err != nil {
		return nil, "", fmt.Errorf("invalid frontmatter YAML: %w", err)
	}
	// yaml.v3 can truncate a float when decoding into *int. Check the
	// original scalar before decoding to keep the JSON and YAML rules alike.
	var fields struct {
		ReadingTime any `yaml:"readingTime"`
	}
	if err := doc.Decode(&fields); err != nil {
		return nil, "", fmt.Errorf("invalid frontmatter YAML: %w", err)
	}
	if fields.ReadingTime != nil {
		if minutes, ok := fields.ReadingTime.(int); !ok || minutes <= 0 {
			return nil, "", fmt.Errorf("readingTime must be a positive integer")
		}
	}
	fm := &Frontmatter{}
	if err := doc.Decode(fm); err != nil {
		return nil, "", fmt.Errorf("invalid frontmatter YAML: %w", err)
	}

	if err := ValidateSort(fm.Sort); err != nil {
		return nil, "", err
	}
	if err := ValidatePageImage(fm.Image); err != nil {
		return nil, "", fmt.Errorf("image: %w", err)
	}

	// Validate growth value
	if fm.Growth != "" && fm.Growth != "seedling" && fm.Growth != "budding" && fm.Growth != "evergreen" {
		return nil, "", fmt.Errorf("invalid growth value: %s (must be seedling, budding, or evergreen)", fm.Growth)
	}

	// Collect remaining content
	var bodyLines []string
	for scanner.Scan() {
		bodyLines = append(bodyLines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, "", fmt.Errorf("read Markdown body: %w", err)
	}

	body := strings.Join(bodyLines, "\n")
	// Trim leading newlines from body
	body = strings.TrimLeft(body, "\n")

	return fm, body, nil
}

// ValidateSort checks the section order used by Markdown and JSON pages.
// An omitted or empty value selects the default date ordering.
func ValidateSort(value string) error {
	switch value {
	case "", "date", "title", "growth":
		return nil
	default:
		return fmt.Errorf("sort must be one of date, title, growth (got %q)", value)
	}
}

// ValidatePageImage accepts a local path or an absolute HTTP(S) URL.
// Site-wide images have a separate, local-only contract.
func ValidatePageImage(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid image URL (for local paths, start with / and encode literal %% as %%25)")
	}
	if strings.TrimSpace(raw) != raw || strings.ContainsAny(raw, "\"<>\\\r\n\t") || strings.HasPrefix(raw, "//") {
		return fmt.Errorf("expected a local path or an absolute HTTP(S) URL")
	}
	if u.IsAbs() {
		if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			return fmt.Errorf("expected an absolute HTTP(S) URL with a host and no user information")
		}
	} else if u.Path == "" {
		return fmt.Errorf("expected a non-empty image path")
	}
	return nil
}

// ParseDate parses the date string from frontmatter
func ParseDate(dateStr string) (time.Time, error) {
	if dateStr == "" {
		return time.Time{}, nil
	}

	formats := []string{
		"2006-01-02",
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05-07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"January 2, 2006",
		"Jan 2, 2006",
	}

	for _, format := range formats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("unrecognized date format: %s", dateStr)
}

// Date aliases in descending priority. Validate every supplied value so a
// typo cannot silently take effect when a higher-priority field is removed.
type dateFields [3]struct{ name, value string }

func (fm *Frontmatter) createdFields() dateFields {
	return dateFields{{"date", fm.Date}, {"created", fm.Created}, {"createdAt", fm.CreatedAt}}
}

func (fm *Frontmatter) modifiedFields() dateFields {
	return dateFields{{"modified", fm.Modified}, {"updated", fm.Updated}, {"updatedAt", fm.UpdatedAt}}
}

func (fields dateFields) first() string {
	for _, field := range fields {
		if field.value != "" {
			return field.value
		}
	}
	return ""
}

func (fields dateFields) parse(fallback time.Time) (time.Time, error) {
	// Visit lower-priority aliases first so the highest priority wins.
	for i := len(fields) - 1; i >= 0; i-- {
		field := fields[i]
		if field.value == "" {
			continue
		}
		parsed, err := ParseDate(field.value)
		if err != nil {
			return time.Time{}, fmt.Errorf("%s: %w", field.name, err)
		}
		fallback = parsed
	}
	return fallback, nil
}

// GetCreatedDate returns the creation date with priority: date > created > createdAt
func (fm *Frontmatter) GetCreatedDate() string { return fm.createdFields().first() }

// GetModifiedDate returns the modified date with priority: modified > updated > updatedAt
func (fm *Frontmatter) GetModifiedDate() string { return fm.modifiedFields().first() }
