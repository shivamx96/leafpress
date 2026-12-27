package content

import (
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var kindMark = ast.NewNodeKind("Mark")

type mark struct{ ast.BaseInline }

func (n *mark) Kind() ast.NodeKind            { return kindMark }
func (n *mark) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// Let Goldmark pair the delimiters so emphasis, code and links inside a
// highlight keep their normal parsing and escaping rules.
type markParser struct{}

func (markParser) Trigger() []byte                                  { return []byte{'='} }
func (markParser) IsDelimiter(b byte) bool                          { return b == '=' }
func (markParser) CanOpenCloser(open, close *parser.Delimiter) bool { return open.Char == close.Char }
func (markParser) OnMatch(_ int) ast.Node                           { return &mark{} }

func (p markParser) Parse(_ ast.Node, block text.Reader, pc parser.Context) ast.Node {
	before := block.PrecendingCharacter()
	if before == '=' {
		return nil
	}
	line, seg := block.PeekLine()
	d := parser.ScanDelimiter(line, before, 2, p)
	if d == nil || d.OriginalLength != 2 {
		return nil
	}
	// Leave compact comparisons such as a==b and c==d alone.
	after, _ := utf8.DecodeRune(line[2:])
	if isWordRune(before) && isWordRune(after) {
		return nil
	}
	// A closing bracket can end a highlight, but should not start
	// one in an equality test such as f()=='x'.
	if unicode.Is(unicode.Pe, before) {
		d.CanOpen = false
	}
	d.Segment = seg.WithStop(seg.Start + 2)
	block.Advance(2)
	pc.PushDelimiter(d)
	return d
}

func (markParser) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindMark, func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString("<mark>")
		} else {
			_, _ = w.WriteString("</mark>")
		}
		return ast.WalkContinue, nil
	})
}
