package content

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPageTextTruncationPreservesUTF8(t *testing.T) {
	page := &Page{HTMLContent: "<p>" + strings.Repeat("é", 5001) + "</p>"}
	plain := page.PlainContent()
	if !utf8.ValidString(plain) || utf8.RuneCountInString(plain) != 5000 {
		t.Fatalf("PlainContent produced invalid or wrong-length UTF-8: valid=%v runes=%d", utf8.ValidString(plain), utf8.RuneCountInString(plain))
	}

	page.HTMLContent = "<p>" + strings.Repeat("界", 156) + "</p>"
	description := page.SEODescription()
	if !utf8.ValidString(description) || utf8.RuneCountInString(description) != 158 {
		t.Fatalf("SEODescription produced invalid or wrong-length UTF-8: %q", description)
	}
}

func TestNormalizeTagsDeduplicatesCaseVariants(t *testing.T) {
	got := NormalizeTags([]string{"Go", "systems", "go", "SYSTEMS", "notes"})
	want := []string{"Go", "systems", "notes"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("NormalizeTags = %v, want %v", got, want)
	}
}

func TestRenderedFootnoteMarkers(t *testing.T) {
	const md = "Growth hit 2024[^1] levels, says CO[^2]. Again[^1].\n\n[^1]: First note.\n[^2]: Second note."
	const want = "Growth hit 2024 levels, says CO. Again. First note. Second note."
	for _, r := range []*Renderer{NewRenderer(nil, false, ""), escapingRenderer(nil, false, "")} {
		html, err := r.Render(md)
		if err != nil {
			t.Fatal(err)
		}
		p := Page{HTMLContent: html}
		if got := p.PlainContent(); got != want || p.SEODescription() != want || CountWords(html) != len(strings.Fields(want)) {
			t.Errorf("footnote text %q, want %q, HTML %s", got, want, html)
		}
	}
}

func TestRenderedTextBoundaries(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"<p>x<sup>2</sup> and <a href='/'>2024</a>.</p>", "x2 and 2024."},
		{"<p>foo<strong>bar</strong>baz and H<sub>2</sub>O.</p>", "foobarbaz and H2O."},
		{"<p>a<em>b</em>, <code>x</code>!</p><div>c<br/>d</div>", "ab, x! c d"},
		{`<p><a title="a > b">A</a>&amp;B &#x3C;sub&#x3E;&amp;lt;</p>`, "A&B <sub>&lt;"},
		{"<ul><li>α</li><li>β</li></ul><table><tr><td>x</td><td>y</td></tr></table>", "α β x y"},
	} {
		p := Page{HTMLContent: tc.source}
		if got := p.PlainContent(); got != tc.want || p.SEODescription() != tc.want {
			t.Errorf("text %q, want %q", got, tc.want)
		}
		if got := CountWords(tc.source); got != len(strings.Fields(tc.want)) {
			t.Errorf("word count for %q = %d", tc.source, got)
		}
	}
	if CountWords(strings.Repeat("word ", 2000)) != 2000 {
		t.Error("word count truncated at search limit")
	}
}

func TestMermaidReadingContent(t *testing.T) {
	p := Page{HTMLContent: `<div>before<div class="extra mermaid"><div>labels</div><img src="hidden"></div>after<img src="shown"></div><pre>sample</pre>`}
	p.UpdateReadingTime()
	if got := p.PlainContent(); got != "before after sample" || p.WordCount != 3 || p.ImageCount != 1 || CountImages(p.HTMLContent) != 1 || CountWords(p.HTMLContent) != 3 {
		t.Errorf("text %q, words %d images %d", got, p.WordCount, p.ImageCount)
	}
}
