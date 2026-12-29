package mention

import (
	"sort"
	"strings"
)

// maxNested is the most quotes and list items inside each other that are
// followed; a text with more has no names from there on.
const maxNested = 100

// block is a paragraph or heading: its lines without the marks of the quotes
// and lists around it.
type block struct {
	text string
	// from is where each line begins in text, at where in the source.
	from, at []int
}

// source is where the byte text[i] is in the source.
func (b *block) source(i int) int {
	n := sort.SearchInts(b.from, i+1) - 1
	return b.at[n] + i - b.from[n]
}

// lines is where each line of text begins and ends.
func (b *block) lines() []span {
	out := make([]span, len(b.from))
	for i, from := range b.from {
		out[i] = span{from, len(b.text)}
		if i > 0 {
			out[i-1].end = from - 1
		}
	}
	return out
}

type span struct{ from, end int }

// cells are the table cells of text; nil when no line can be the one under a
// table's head. That line says how many cells of a row are drawn.
func (b *block) cells() []span {
	columns := 0
	lines := b.lines()
	for _, l := range lines[1:] {
		line := b.text[l.from:l.end]
		if strings.Contains(line, "-") && strings.Trim(line, "|:- \t\r") == "" {
			if n := len(rowCells(b.text, l)); columns == 0 || n < columns {
				columns = n
			}
		}
	}
	if columns == 0 {
		return nil
	}
	var out []span
	for _, l := range lines {
		row := rowCells(b.text, l)
		out = append(out, row[:min(columns, len(row))]...)
	}
	return out
}

// rowCells splits a line at each | but those at its ends and those after a \.
func rowCells(text string, l span) []span {
	for l.from < l.end && strings.IndexByte(" \t\r", text[l.end-1]) >= 0 {
		l.end--
	}
	l.from = min(skipSpace(text, l.from), l.end)
	if l.from < l.end && text[l.from] == '|' {
		l.from++
	}
	var out []span
	from := l.from
	for i := l.from; i < l.end; i++ {
		if text[i] == '|' && text[i-min(i, 1)] != '\\' {
			out = append(out, span{from, i})
			from = i + 1
		}
	}
	if from < l.end || len(out) == 0 {
		out = append(out, span{from, l.end})
	}
	return out
}

type leaf int

const (
	noLeaf leaf = iota
	paragraph
	fenced
	html
)

// container is a quote or a list item.
type container struct {
	quote bool
	// indent is how far the text of an item is in.
	indent int
	// empty is an item with nothing yet: a blank line ends it.
	empty bool
}

// splitter reads a text line by line, as CommonMark's first phase does.
type splitter struct {
	out  []block
	defs labels

	open []container
	leaf leaf
	para []line // the lines of an open paragraph
	// until ends the open leaf: the fence, or what ends the HTML ("" for a
	// blank line).
	until string
}

func splitBlocks(src string) ([]block, labels) {
	s := splitter{defs: labels{}}
	for at := 0; at < len(src) && len(s.open) <= maxNested; {
		text, _, _ := strings.Cut(src[at:], "\n")
		s.line(line{text: text, src: at})
		at += len(text) + 1
	}
	s.closeTo(0)
	return s.out, s.defs
}

func (s *splitter) line(l line) {
	matched := s.match(&l)
	if matched == len(s.open) && (s.leaf == fenced || s.leaf == html) {
		s.insideLeaf(&l)
		return
	}
	for !l.blank() && len(s.open) <= maxNested {
		if l.indent() >= 4 {
			if s.leaf != paragraph {
				s.closeTo(matched) // indented code
				return
			}
			break
		}
		if s.startLeaf(&l, matched) {
			return
		}
		c, ok := s.startContainer(&l, matched)
		if !ok {
			break
		}
		s.closeTo(matched)
		s.open = append(s.open, c)
		matched++
	}
	if l.blank() {
		s.closeTo(matched)
		return
	}
	if s.leaf != paragraph { // else it goes on, also without the marks around it
		s.closeTo(matched)
		s.leaf = paragraph
	}
	l.skip(l.indent())
	s.para = append(s.para, l)
}

// match takes the marks of the open quotes and items off l and returns how
// many of them go on.
func (s *splitter) match(l *line) int {
	for i := range s.open {
		c := &s.open[i]
		switch {
		case c.quote:
			if !l.quoteMark() {
				return i
			}
		case l.blank():
			if c.empty {
				// CommonMark keeps the outer item, but the server renderer
				// ends the whole list. The next indent can be code there.
				for j := range i {
					if !s.open[j].quote {
						return j
					}
				}
				return i
			}
		case l.indent() < c.indent:
			return i
		default:
			l.skip(c.indent)
			c.empty = false
		}
	}
	return len(s.open)
}

func (s *splitter) insideLeaf(l *line) {
	rest := strings.Trim(l.rest(), space)
	switch {
	case s.leaf == html && s.until == "":
		if rest == "" {
			s.leaf = noLeaf
		}
	case s.leaf == html:
		if endsHTML(rest, s.until) {
			s.leaf = noLeaf
		}
	case l.indent() < 4 && len(rest) >= len(s.until) && strings.Trim(rest, s.until[:1]) == "":
		s.leaf = noLeaf
	}
}

// startLeaf reads a line that is a block by itself or begins code or HTML.
func (s *splitter) startLeaf(l *line, matched int) bool {
	rest := strings.TrimLeft(l.rest(), " \t")
	level := len(rest) - len(strings.TrimLeft(rest, "#"))
	switch {
	case isUnderline(rest) && s.leaf == paragraph && matched == len(s.open), isRule(rest):
		s.closeTo(matched)
	case level >= 1 && level <= 6 && strings.TrimLeft(rest[level:], " \t\r") != rest[level:], level >= 1 && level <= 6 && len(rest) == level:
		s.closeTo(matched)
		l.skip(l.indent())
		s.out = append(s.out, block{text: l.text[l.at+level:], from: []int{0}, at: []int{l.src + l.at + level}})
	case fenceOf(rest) != "":
		s.closeTo(matched)
		s.leaf, s.until = fenced, fenceOf(rest)
	default:
		until, ok := htmlBlock(rest, s.leaf == paragraph)
		if !ok {
			return false
		}
		s.closeTo(matched)
		s.leaf, s.until = html, until
		if until != "" {
			s.insideLeaf(l)
		}
	}
	return true
}

func (s *splitter) startContainer(l *line, matched int) (container, bool) {
	if l.quoteMark() {
		return container{quote: true}, true
	}
	in := l.indent()
	rest := strings.TrimLeft(l.rest(), " \t")
	width := itemMark(rest)
	if width == 0 {
		return container{}, false
	}
	empty := strings.Trim(rest[width:], space) == ""
	if s.leaf == paragraph && matched == len(s.open) && (empty || width > 1 && strings.TrimLeft(rest[:width-1], "0") != "1") {
		return container{}, false // "in\n1999. It" is no list
	}
	l.skip(in)
	l.at, l.col = l.at+width, l.col+width
	gap := l.indent()
	if empty || gap > 4 {
		gap = 1
	}
	l.skip(gap)
	return container{indent: in + width + gap, empty: empty}, true
}

// closeTo ends the open leaf and all but the first n containers.
func (s *splitter) closeTo(n int) {
	if s.leaf == paragraph {
		var text strings.Builder
		b := block{}
		for i, l := range s.para {
			if i > 0 {
				text.WriteByte('\n')
			}
			b.from, b.at = append(b.from, text.Len()), append(b.at, l.src+l.at)
			text.WriteString(l.text[l.at:])
		}
		b.text = text.String()
		s.out = append(s.out, s.defs.take(b))
	}
	s.leaf, s.para, s.open = noLeaf, nil, s.open[:min(n, len(s.open))]
}
