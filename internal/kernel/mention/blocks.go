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
	firstInItem bool
	text        string
	// from is where each line begins in text, at where in the source.
	from, at []int
	// farIn are the lines four columns in or more: none is the one under a
	// table's head.
	farIn ascending
	// head is the line that begins the table the server draws, and columns how
	// many cells of each row it shows. Without a table columns is 0.
	head, columns int
}

// ascending are numbers from low to high, asked for in the same order: at
// only goes forward, so asking for each line of a long text stays cheap.
type ascending struct {
	numbers []int
	at      int
	steps   int // numbers looked at in all, for the test
}

func (a *ascending) has(n int) bool {
	for ; a.at < len(a.numbers); a.at++ {
		a.steps++
		if a.numbers[a.at] >= n {
			return a.numbers[a.at] == n
		}
	}
	return false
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

// findTable looks for the table that the server draws: only a head with no
// more cells than the line under it has makes one.
func (b *block) findTable() {
	if !strings.Contains(b.text, "-") {
		return
	}
	lines := b.lines()
	for i, l := range lines[1:] {
		columns := columnsOf(b.text[l.from:l.end])
		head := b.text[lines[i].from:lines[i].end]
		if columns == 0 || b.farIn.has(i+1) || strings.Trim(head, space) == "" {
			continue
		}
		if len(rowCells(b.text, lines[i])) <= columns {
			b.head, b.columns = i, columns
		}
		return
	}
}

// hidden: the server draws no paragraph here, only a table or nothing.
func (b *block) hidden() bool {
	end := len(b.text)
	if b.columns > 0 {
		end = b.from[b.head]
	}
	return strings.Trim(b.text[:end], space) == ""
}

// columnsOf is how many columns the line under a table's head sets, or 0.
func columnsOf(line string) int {
	cols := strings.Split(strings.Trim(line, space), "|")
	if cols[0] == "" {
		cols = cols[1:]
	}
	if n := len(cols); n > 0 && cols[n-1] == "" {
		cols = cols[:n-1]
	}
	for _, c := range cols {
		c = strings.TrimSuffix(strings.TrimPrefix(strings.Trim(c, space), ":"), ":")
		if c == "" || strings.Trim(c, "-") != "" {
			return 0
		}
	}
	return len(cols)
}

// hasRule reports whether a line is made of what the one under a table's head
// is made of, also when it makes no table: then a name can follow a |.
func (b *block) hasRule() bool {
	for _, l := range b.lines()[1:] {
		line := b.text[l.from:l.end]
		if strings.Contains(line, "-") && strings.Trim(line, "|:- \t\r") == "" {
			return true
		}
	}
	return false
}

// cells are the cells of the table that are drawn, and the text before it.
func (b *block) cells() []span {
	out := []span{{0, b.from[b.head]}}
	for _, l := range b.lines()[b.head:] {
		row := rowCells(b.text, l)
		out = append(out, row[:min(b.columns, len(row))]...)
	}
	return out
}

// rowCells splits a line at each | but one at each end and those after a \.
// As on the page, an empty rest behind the last | is no cell.
func rowCells(text string, l span) []span {
	for l.from < l.end && strings.IndexByte(" \t\r", text[l.end-1]) >= 0 {
		l.end--
	}
	l.from = min(skipSpace(text, l.from), l.end)
	if l.from < l.end && text[l.from] == '|' {
		l.from++
	}
	if l.from < l.end && text[l.end-1] == '|' {
		l.end--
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
	started bool // already has a child block
	quote   bool
	// indent is how far the text of an item is in.
	indent int
	// empty is an item with nothing yet: a blank line ends it.
	empty bool
	// mark is the - or . of an item: another one begins another list.
	mark byte
}

// splitter reads a text line by line, as CommonMark's first phase does.
type splitter struct {
	out  []block
	defs labels

	open        []container
	leaf        leaf
	firstInItem bool
	para        []line // the lines of an open paragraph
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
	first := false
	for !l.blank() && len(s.open) <= maxNested {
		if matched > 0 {
			parent := &s.open[matched-1]
			first = !parent.quote && !parent.started
			parent.started = true
		}
		if l.indent() >= 4 {
			if s.leaf != paragraph {
				s.closeTo(matched) // indented code
				return
			}
			break
		}
		if s.startLeaf(&l, matched, first) {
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
		s.firstInItem = first
	}
	l.farIn = l.indent() >= 4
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
		case l.indent() < c.indent, c.empty && l.otherList(c.mark):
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
func (s *splitter) startLeaf(l *line, matched int, first bool) bool {
	rest := strings.TrimLeft(l.rest(), " \t")
	level := len(rest) - len(strings.TrimLeft(rest, "#"))
	switch {
	case isUnderline(rest) && s.leaf == paragraph && matched == len(s.open):
		if !s.underline(matched) {
			return s.startLeaf(l, matched, first) // no text to be a heading: the line is read by itself
		}
	case isRule(rest):
		s.closeTo(matched)
	case level >= 1 && level <= 6 && strings.TrimLeft(rest[level:], " \t\r") != rest[level:], level >= 1 && level <= 6 && len(rest) == level:
		s.closeTo(matched)
		l.skip(l.indent())
		s.out = append(s.out, block{firstInItem: first, text: l.text[l.at+level:], from: []int{0}, at: []int{l.src + l.at + level}})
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

// underline ends the paragraph above a line that can make it a heading, and
// reports whether it does. The page takes the space off the paragraph's lines
// before it looks for a table there, and a last line of only dashes makes none.
func (s *splitter) underline(matched int) bool {
	for i := range s.para {
		s.para[i].farIn = i == len(s.para)-1 && strings.Trim(strings.Trim(s.para[i].rest(), space), "-") == ""
	}
	s.closeTo(matched)
	return !s.out[len(s.out)-1].hidden()
}

func (s *splitter) startContainer(l *line, matched int) (container, bool) {
	if l.quoteMark() {
		return container{quote: true}, true
	}
	in := l.indent()
	rest := strings.TrimLeft(l.rest(), " \t")
	width := itemMark(rest)
	if width == 0 || l.tabNext() {
		return container{}, false
	}
	empty := strings.Trim(rest[width:], space) == ""
	if s.leaf == paragraph && matched == len(s.open) && (empty || width > 1 && strings.TrimLeft(rest[:width-1], "0") != "1") {
		return container{}, false // "in\n1999. It" is no list
	}
	l.skip(in)
	l.at, l.col = l.at+width, l.col+width
	// The server renderer counts a tab here as if the line began with this
	// item, but only the space it takes off, not what is left behind it.
	gap := (&line{text: rest[width:], col: in + width}).indent()
	if empty || gap > 4 {
		gap = 1
		tab := strings.HasPrefix(l.rest(), "\t")
		l.skip(1)
		if tab {
			l.pad = 3 - (in+width)%4
		}
	} else {
		l.skip(l.indent())
	}
	return container{indent: in + width + gap, empty: empty, mark: rest[width-1]}, true
}

// closeTo ends the open leaf and all but the first n containers.
func (s *splitter) closeTo(n int) {
	if s.leaf == paragraph {
		var text strings.Builder
		b := block{firstInItem: s.firstInItem}
		for i, l := range s.para {
			if i > 0 {
				text.WriteByte('\n')
			}
			b.from, b.at = append(b.from, text.Len()), append(b.at, l.src+l.at)
			if l.farIn {
				b.farIn.numbers = append(b.farIn.numbers, i)
			}
			text.WriteString(l.text[l.at:])
		}
		b.text = text.String()
		b = s.defs.take(b)
		b.findTable()
		s.out = append(s.out, b)
	}
	s.leaf, s.para, s.open = noLeaf, nil, s.open[:min(n, len(s.open))]
}
