package markdown

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// RenderNote is RenderFiles for a note a person writes: each line typed is a
// line read, as in the editor. A line that starts at the margin under a list
// or a quote is no part of it.
func (r *Renderer) RenderNote(markdown string, files map[string]string) string {
	ctx := parser.NewContext()
	if len(files) > 0 {
		ctx.Set(filesKey, files)
	}
	return r.convert(markdown, true, ctx)
}

// marginLines starts a paragraph where Markdown would take a line at the
// margin into the last paragraph of a list or quote it is not marked as in
// ("lazy continuation"). It comes after every other block, so a line that
// starts one of those is still that.
type marginLines struct{ parser.BlockParser }

func (marginLines) CanInterruptParagraph() bool { return true }

func (m marginLines) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	last := pc.LastOpenedBlock().Node
	if last == nil || !ast.IsParagraph(last) || last.Parent() == parent {
		return nil, parser.NoChildren
	}
	if line, segment := r.PeekLine(); segment.Padding > 0 || len(line) == 0 || util.IsSpace(line[0]) {
		return nil, parser.NoChildren
	}
	return m.BlockParser.Open(parent, r, pc)
}

// atMargin reports whether the block still open is a paragraph of marginLines.
func atMargin(pc parser.Context) bool {
	_, ok := pc.LastOpenedBlock().Parser.(marginLines)
	return ok
}

// listsGoOn lets a list go on after a line at the margin under it, as in
// "1. a", "b", "2. c". Markdown starts only a list of "1." or of an item with
// words right under a line of text, so that "1986." at the start of a line
// stays a year: a number must be the next one.
type listsGoOn struct{ parser.BlockParser }

func (l listsGoOn) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	node, state := l.BlockParser.Open(parent, r, pc)
	if node != nil || !atMargin(pc) {
		return node, state
	}
	before, ok := pc.LastOpenedBlock().Node.PreviousSibling().(*ast.List)
	if !ok {
		return nil, parser.NoChildren
	}
	open := pc.OpenedBlocks()
	pc.SetOpenedBlocks(open[:len(open)-1])
	defer pc.SetOpenedBlocks(open)
	node, state = l.BlockParser.Open(parent, r, pc)
	if list, ok := node.(*ast.List); !ok || list.IsOrdered() && list.Start != before.Start+before.ChildCount() {
		return nil, parser.NoChildren
	}
	return node, state
}

// noUnderline keeps --- under a line at the margin the rule it is under a
// list, not a heading's underline.
type noUnderline struct{ parser.BlockParser }

func (u noUnderline) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	if atMargin(pc) {
		return nil, parser.NoChildren
	}
	return u.BlockParser.Open(parent, r, pc)
}

// underlinePriority is goldmark's for headings marked by the line under them;
// their parser has no name or fixed value to know it by.
const underlinePriority = 100

// lineBlocks are the block parsers of a note.
func lineBlocks(blocks []util.PrioritizedValue) []util.PrioritizedValue {
	for i, p := range blocks {
		if b, ok := p.Value.(boundedLists); ok {
			blocks[i].Value = listsGoOn{b}
		}
		if p.Priority == underlinePriority {
			blocks[i].Value = noUnderline{p.Value.(parser.BlockParser)}
		}
	}
	return append(blocks, util.Prioritized(marginLines{parser.NewParagraphParser()}, 1001))
}

// plainAlt keeps a picture's description over two lines free of tags: it is
// an attribute, where <br> would be read out.
type plainAlt struct{}

func (plainAlt) Transform(doc *ast.Document, r text.Reader, _ parser.Context) {
	if !bytes.Contains(r.Source(), []byte("![")) {
		return
	}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		t, ok := n.(*ast.Text)
		if !ok || !entering || !t.SoftLineBreak() && !t.HardLineBreak() {
			return ast.WalkContinue, nil
		}
		for up := n.Parent(); up != nil; up = up.Parent() {
			if up.Kind() == ast.KindImage {
				t.SetSoftLineBreak(false)
				t.SetHardLineBreak(false)
				n.Parent().InsertAfter(n.Parent(), n, ast.NewString([]byte(" ")))
				break
			}
		}
		return ast.WalkContinue, nil
	})
}

// codeLines draws code inside text with its line breaks: two backticks lines
// apart would else join all between them.
type codeLines struct{ html.Config }

func (c codeLines) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindCodeSpan, c.render)
}

func (c codeLines) render(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString("</code>")
		return ast.WalkContinue, nil
	}
	_, _ = w.WriteString("<code>")
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		line, broken := bytes.CutSuffix(child.(*ast.Text).Segment.Value(src), []byte("\n"))
		c.Writer.RawWrite(w, line)
		if broken {
			_, _ = w.WriteString("<br>\n")
		}
	}
	return ast.WalkSkipChildren, nil
}
