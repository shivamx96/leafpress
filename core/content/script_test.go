package content

import (
	"strings"
	"testing"
)

func TestSuperscript(t *testing.T) {
	for _, r := range []*Renderer{NewRenderer(nil, false, ""), escapingRenderer(nil, false, "")} {
		for _, tc := range []struct{ md, want string }{
			{"x^2^ and 10^-12^.", "x<sup>2</sup> and 10<sup>-12</sup>."},
			{"**x^n+1^** and y^α^", "<strong>x<sup>n+1</sup></strong> and y<sup>α</sup>"},
			{"x^2 + y^2", "x^2 + y^2"},
			{"x^2+y^2=z^2", "x^2+y^2=z^2"},
			{"$x^2+y^2$ and ^_^", "$x^2+y^2$ and ^_^"},
			{"x^-1+y^-1", "x^-1+y^-1"},
			{"10^-3*10^-2", "10^-3*10^-2"},
			{"$x^{2}+y^{2}$", "$x^{2}+y^{2}$"},
			{"x^(a+b)*y^(c)", "x^(a+b)*y^(c)"},
			{"^-^ and ^.^ and (^o^)", "^-^ and ^.^ and (^o^)"},
			{"hi^_^ 你好^_^", "hi^_^ 你好^_^"},
			{"*x*^2^", "<em>x</em><sup>2</sup>"},
			{"**R**^2^", "<strong>R</strong><sup>2</sup>"},
			{"`v`^2^", "<code>v</code><sup>2</sup>"},
			{"Cl^-^", "Cl<sup>-</sup>"},
			{"(x+y)^2^", "(x+y)<sup>2</sup>"},
			{"10^-3^+10^-2^", "10<sup>-3</sup>+10<sup>-2</sup>"},
			{"x^2^+y^2^", "x<sup>2</sup>+y<sup>2</sup>"},
			{"a^n^b", "a^n^b"},
			{"^^x^^ and ^open", "^^x^^ and ^open"},
			{"x\\^2^ and x^2\\^", "x^2^ and x^2^"},
			{"`x^2^`", "<code>x^2^</code>"},
			{"x^2^[^a]\n\n[^a]: Footnote", "x<sup>2</sup><sup id=\"fnref"},
			{"## Area x^2^", "Area x<sup>2</sup>"},
			{"| m^2^ |\n| --- |\n| s^-1^ |", "<td>s<sup>-1</sup></td>"},
			{"[x^2^](https://example.org)", "x<sup>2</sup> ↗"},
		} {
			got, _ := r.Render(tc.md)
			if !strings.Contains(got, tc.want) {
				t.Errorf("Render(%q) = %q, want %q", tc.md, got, tc.want)
			}
		}
	}
}
