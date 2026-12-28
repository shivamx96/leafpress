package content

import (
	"strings"
	"testing"
)

func TestMarkdownHighlights(t *testing.T) {
	for _, r := range []*Renderer{NewRenderer(nil, false, ""), escapingRenderer(nil, false, "")} {
		for _, tc := range []struct{ md, want string }{
			{"==one **two**== and ==three==", "<mark>one <strong>two</strong></mark> and <mark>three</mark>"},
			{"==x^2^ and `a==b`==", "<mark>x<sup>2</sup> and <code>a==b</code></mark>"},
			{"Title\n===", "<h1"},
			{"a()=='x' or b()=='y'", "a()==&lsquo;x&rsquo; or b()==&lsquo;y&rsquo;"},
			{"==x==^2^", "<mark>x</mark><sup>2</sup>"},
			{"==call f()==", "<mark>call f()</mark>"},
			{"if a==b and c==d", "if a==b and c==d"},
			{"==one==, ==two==!", "<mark>one</mark>, <mark>two</mark>!"},
			{"===a=== or ==unclosed", "===a=== or ==unclosed"},
			{"== spaced == and a == b", "== spaced == and a == b"},
			{"\\==escaped==", "==escaped=="},
			{"`==x==`", "<code>==x==</code>"},
			{"[==here==](/a/)", "<a href=\"/a/\"><mark>here</mark></a>"},
			{"| Key |\n| --- |\n| ==word== |", "<td><mark>word</mark></td>"},
		} {
			got, _ := r.Render(tc.md)
			if !strings.Contains(got, tc.want) {
				t.Errorf("Render(%q)=%q, want %q", tc.md, got, tc.want)
			}
		}
	}
}
