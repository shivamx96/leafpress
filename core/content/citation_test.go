package content

import (
	"strings"
	"testing"
)

func TestBlockquoteCitations(t *testing.T) {
	for _, escape := range []bool{false, true} {
		r := NewRenderer(nil, false, "")
		r.SetEscapeRawHTML(escape)
		for _, tc := range []struct{ markdown, want string }{
			{"> - First\n> - Second", "<ul>\n<li>First</li>\n<li>Second</li>\n</ul>"},
			{"> Intro\n>\n> - First\n> - Second", "<ul>\n<li>First</li>\n<li>Second</li>\n</ul>"},
			{"> - Only", "<li>Only</li>"},
			{"> Intro\n>\n> - [x] Done", "<li><input"},
			{"> Intro\n>\n> - First\n>   - Nested", "<li>Nested</li>"},
			{"> — First\n>\n> More text", "<p>— First</p>"},
			{"> Quote\n>\n> - *Author*", "<cite><em>Author</em></cite>"},
			{"> Quote\n>\n> — **Author**", "<cite><strong>Author</strong></cite>"},
			{"> Quote\n>\n> – Author", "<cite>Author</cite>"},
			{"> Quote\n>\n> &mdash; Author", "<cite>Author</cite>"},
			{"> Quote\n>\n> &#8211; *Author*", "<cite><em>Author</em></cite>"},
			{"> Quote\n>\n> &amp; Author", "<p>&amp; Author</p>"},
		} {
			got, _ := r.Render(tc.markdown)
			if !strings.Contains(got, tc.want) || strings.Count(got, "<cite>") != strings.Count(tc.want, "<cite>") {
				t.Errorf("escape=%t rendering %q, want %q in %s", escape, tc.markdown, tc.want, got)
			}
		}
	}
}
