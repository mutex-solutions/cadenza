// Keep normal Markdown rules inside each block, leaving excess markup as text.

package markdown

import (
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

const (
	maxQuoteDepth      = 32
	maxListDepth       = 32
	maxUnfinishedLinks = 256
)

// boundedLists opens no list inside maxListDepth others; its marks stay text.
type boundedLists struct{ parser.BlockParser }

func (l boundedLists) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	depth := 0
	for n := parent; n != nil; n = n.Parent() {
		if n.Kind() == ast.KindList {
			depth++
			if depth == maxListDepth {
				return nil, parser.NoChildren
			}
		}
	}
	return l.BlockParser.Open(parent, r, pc)
}

type boundedQuotes struct{ parser.BlockParser }

func (q boundedQuotes) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	depth := 0
	for n := parent; n != nil; n = n.Parent() {
		if n.Kind() == ast.KindBlockquote {
			depth++
			if depth == maxQuoteDepth {
				return nil, parser.NoChildren
			}
		}
	}
	return q.BlockParser.Open(parent, r, pc)
}

var unfinishedLinks = parser.NewContextKey()

type boundedLinks struct{ parser.InlineParser }

func (l boundedLinks) Parse(parent ast.Node, r text.Reader, pc parser.Context) ast.Node {
	count, _ := pc.Get(unfinishedLinks).(int)
	if count >= maxUnfinishedLinks {
		return nil
	}
	line, start := r.PeekLine()
	destination := len(line) >= 2 && line[0] == ']' && line[1] == '('
	n := l.InlineParser.Parse(parent, r, pc)
	// An unfinished destination can leave a shortcut reference instead.
	// Either way the parser did not advance past the opening parenthesis.
	if destination {
		if _, end := r.Position(); end.Start <= start.Start+1 {
			pc.Set(unfinishedLinks, count+1)
		}
	}
	return n
}

func (l boundedLinks) CloseBlock(parent ast.Node, r text.Reader, pc parser.Context) {
	pc.Set(unfinishedLinks, nil)
	l.InlineParser.(parser.CloseBlocker).CloseBlock(parent, r, pc)
}
