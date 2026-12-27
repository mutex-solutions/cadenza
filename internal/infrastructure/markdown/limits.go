// Keep normal Markdown rules inside each block, leaving excess markup as text.

package markdown

import (
	"bytes"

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

// Goldmark removes each definition by shifting all the following lines.
// Give it at most this many possible definitions at once. Keep its parser
// context across batches: the first definition of each label still wins.
const referenceBatch = 256

type boundedReferences struct{}

// Hold back the last definition: its title may continue past the batch.
type referenceWindow struct {
	parser.Context
	last parser.Reference
}

func (w *referenceWindow) AddReference(ref parser.Reference) {
	if w.last != nil {
		w.Context.AddReference(w.last)
	}
	w.last = ref
}

func (boundedReferences) Transform(p *ast.Paragraph, r text.Reader, pc parser.Context) {
	lines := p.Lines()
	for lines.Len() > referenceBatch {
		end := referenceEnd(lines, r.Source())
		if end == lines.Len() {
			break
		}
		// Use a separate prefix: Goldmark may remove it from the tree. The
		// original paragraph keeps any ordinary text together in one block.
		prefix := ast.NewParagraph()
		prefix.SetBlankPreviousLines(p.HasBlankPreviousLines())
		prefix.Lines().AppendAll(lines.Sliced(0, end))
		parent := p.Parent()
		parent.InsertBefore(parent, p, prefix)
		window := &referenceWindow{Context: pc}
		parser.LinkReferenceParagraphTransformer.Transform(prefix, r, window)
		used := end - prefix.Lines().Len()
		if prefix.Parent() != nil {
			parent.RemoveChild(parent, prefix)
		}
		if used == 0 {
			return
		}
		// Reparse the last definition with the next batch unless it was
		// the only one (for instance, hundreds of markers in prose).
		last := p.PreviousSibling()
		start := last.Lines().At(0).Start
		if start >= lines.At(0).Stop {
			parent.RemoveChild(parent, last)
			for used > 0 && lines.At(used-1).Stop > start {
				used--
			}
		} else {
			pc.AddReference(window.last)
		}
		lines.SetSliced(used, lines.Len())
		p.SetBlankPreviousLines(false)
	}
	parser.LinkReferenceParagraphTransformer.Transform(p, r, pc)
}

// Count possible ends of labels, not lines: a definition may span lines.
func referenceEnd(lines *text.Segments, src []byte) int {
	count := 0
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		line := seg.Value(src)
		if bytes.Contains(line, []byte("]:")) {
			count++
			if count > referenceBatch {
				return i
			}
		}
	}
	return lines.Len()
}
