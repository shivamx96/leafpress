package content

import (
	"bytes"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Scripts are short, unspaced runs of text. Parse them as inline nodes so
// Markdown escapes, code spans, link destinations and footnotes keep priority.
var kindScript = ast.NewNodeKind("Script")

type script struct{ ast.BaseInline }

func (n *script) Kind() ast.NodeKind            { return kindScript }
func (n *script) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type scriptParser struct{}

func (scriptParser) Trigger() []byte { return []byte{'^'} }

func (scriptParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, seg := block.PeekLine()
	if block.PrecendingCharacter() == '^' || len(line) < 3 || line[1] == '^' {
		return nil
	}
	end := bytes.IndexByte(line[1:], '^') + 1
	if end < 2 || end+1 < len(line) && line[end+1] == '^' {
		return nil
	}
	body := line[1:end]
	if bytes.IndexFunc(body, unicode.IsSpace) >= 0 || bytes.ContainsAny(body, "\\`[]<>") {
		return nil
	}
	// Keep the whole emoticon literal so the underscores of two ^_^
	// faces cannot pair as Markdown emphasis.
	if len(bytes.Trim(line[1:end], "_")) == 0 {
		block.Advance(end + 1)
		return ast.NewTextSegment(seg.WithStop(seg.Start + end + 1))
	}
	if !validSuperscript(block.PrecendingCharacter(), line[1:end], line[end+1:]) {
		return nil
	}
	n := &script{}
	n.AppendChild(n, ast.NewTextSegment(text.NewSegment(seg.Start+1, seg.Start+end)))
	block.Advance(end + 1)
	return n
}

func (scriptParser) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindScript, func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString("<sup>")
		} else {
			_, _ = w.WriteString("</sup>")
		}
		return ast.WalkContinue, nil
	})
}

// The base may end in Markdown punctuation (emphasis, a code span or
// a subscript). Exclude whitespace and opening brackets.
// A second caret followed by an operand can start another power instead
// of closing the first one, as in x^2+y^2 or x^-1+y^-1.
func validSuperscript(before rune, body, after []byte) bool {
	if unicode.IsSpace(before) || unicode.Is(unicode.Ps, before) {
		return false
	}
	next, size := utf8.DecodeRune(after)
	if isWordRune(next) || next == '(' || next == '{' {
		return false
	}
	if next == '-' || next == '+' || next == '−' {
		operand, _ := utf8.DecodeRune(after[size:])
		_, first := utf8.DecodeRune(body)
		if (isWordRune(operand) || operand == '(' || operand == '{') && bytes.ContainsAny(body[first:], "+-−*/×÷=") {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}
