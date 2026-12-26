package content

import (
	"bytes"
	"html"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

type citation struct{ ast.BaseBlock }

var kindCitation = ast.NewNodeKind("Citation")

func (c *citation) Kind() ast.NodeKind { return kindCitation }
func (c *citation) Dump(source []byte, level int) {
	ast.DumpHelper(c, source, level, nil, nil)
}

// Inspect the final block of each quote before rendering. Matching HTML here
// would let a citation consume multiple list items or cross quote boundaries.
func markCitations(document ast.Node, source []byte) {
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if quote, ok := node.(*ast.Blockquote); ok && !entering {
			if body := citationBody(quote, source); body != nil {
				cite := &citation{}
				for body.HasChildren() {
					cite.AppendChild(cite, body.FirstChild())
				}
				quote.ReplaceChild(quote, quote.LastChild(), cite)
			}
		}
		return ast.WalkContinue, nil
	})
}

func citationBody(quote *ast.Blockquote, source []byte) ast.Node {
	switch last := quote.LastChild().(type) {
	case *ast.Paragraph:
		first, ok := last.FirstChild().(*ast.Text)
		if !ok {
			return nil
		}
		value := first.Segment.Value(source)
		_, size := utf8.DecodeRune(value)
		dash := string(value[:size])
		if dash == "&" {
			// Entities are still encoded at this point in the Markdown tree.
			end := bytes.IndexByte(value, ';')
			if end < 0 {
				return nil
			}
			size = end + 1
			dash = html.UnescapeString(string(value[:size]))
		}
		if dash != "—" && dash != "–" && dash != "-" {
			return nil
		}
		rest := first.Segment.WithStart(first.Segment.Start + size)
		rest = rest.TrimLeftSpace(source)
		if rest.IsEmpty() && first.NextSibling() == nil {
			return nil
		}
		first.Segment = rest
		// Goldmark can split the dash and the following space across text nodes.
		if next, ok := first.NextSibling().(*ast.Text); ok && rest.IsEmpty() {
			next.Segment = next.Segment.TrimLeftSpace(source)
		}
		return last
	case *ast.List:
		// Goldmark parses "- Author" as a list. Only accept a single,
		// plain item following quote text, never a task or nested list.
		if _, ok := last.PreviousSibling().(*ast.Paragraph); !ok || last.Marker != '-' || last.ChildCount() != 1 {
			return nil
		}
		item := last.FirstChild()
		if item.ChildCount() != 1 {
			return nil
		}
		body, ok := item.FirstChild().(*ast.TextBlock)
		if !ok || !body.HasChildren() || body.FirstChild().Kind() == extast.KindTaskCheckBox {
			return nil
		}
		return body
	}
	return nil
}

type citationRenderer struct{}

func (citationRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindCitation, func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString("<cite>")
		} else {
			_, _ = w.WriteString("</cite>\n")
		}
		return ast.WalkContinue, nil
	})
}
