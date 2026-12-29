package template

import "strings"

// label reads the words in brackets after a node, or between the bars of an
// arrow. Without quotes around them, a bracket or a quote ends them.
func (s *flowScan) label() {
	rest, node := s.rest(), s.node
	if s.spaced && node != "" && rest[0] != '|' {
		s.tell("there is a space between "+shown(node)+" and its label", "write "+shown(node)+shown(strings.TrimLeft(s.restOfLine(), " ")))
		return
	}
	open, closes := labelShape(rest)
	in := rest[len(open):]
	if strings.HasPrefix(in, `"`) {
		s.skip(len(open))
		s.quoted()
		s.closing(closes)
		return
	}
	if !strings.ContainsAny(node, wordStops) && s.stopFrom(s.at+len(open)) == '@' {
		s.brackets(node, open, in, closes, `an "@" in its label`)
		return
	}
	stop := strings.IndexAny(in, labelStops)
	if end := closedAt(in, stop, closes); end > 0 {
		s.skip(len(open) + end)
		s.node = ""
		return
	}
	if open == "[/" || open == `[\` {
		s.brackets(node, "[", open[1:]+in, []string{"]"}, "a label that starts with "+open[1:]+", which makes another shape")
		return
	}
	if stop < 0 || strings.Contains(in[:stop], "\n") {
		s.tell("the label in "+shown(s.restOfLine())+" is never closed", "close it with "+closes[0])
		return
	}
	s.brackets(node, open, in, closes, wrongIn(in, stop))
}

// labelShape is the bracket that rest starts with, and what closes it.
func labelShape(rest string) (open string, closes []string) {
	for _, l := range labelShapes {
		if strings.HasPrefix(rest, l.open) {
			return l.open, l.close
		}
	}
	return rest[:1], nil
}

// closing skips what closes a label, if it is here.
func (s *flowScan) closing(closes []string) {
	for _, c := range closes {
		if strings.HasPrefix(s.rest(), c) {
			s.skip(len(c))
			return
		}
	}
}

// wrongIn names the character at stop, which ends the words of a label too early.
func wrongIn(in string, stop int) string {
	switch {
	case in[stop] == '"' && strings.TrimSpace(in[:stop]) == "":
		return "a space before the quotes"
	case in[stop] == '"':
		return "quotes inside its label"
	case in[stop] == '|':
		return `a "|" inside its label`
	}
	return "brackets inside its label"
}

// labelStops end the words of a label that has no quotes around them.
const labelStops = "[](){}|\""

// closedAt is where the label ends when the first of labelStops in it, at
// stop, belongs to what closes it; else 0.
func closedAt(in string, stop int, closes []string) int {
	for _, c := range closes {
		// A slanted shape closes with its slash, then the bracket.
		from := stop - strings.IndexAny(c, labelStops)
		if stop >= 0 && from >= 0 && strings.HasPrefix(in[from:], c) {
			return from + len(c)
		}
	}
	return 0
}

// wordStops end a word, and an "@" is what is looked for in it.
const wordStops = " \t\n\"@"

// stopFrom is the first of wordStops from at on, or 0. Labels often stand in
// one long word, so the place is kept for those after this one.
func (s *flowScan) stopFrom(at int) byte {
	if at > s.stop || !s.looked {
		s.looked, s.stop = true, len(s.src)
		if i := strings.IndexAny(s.src[at:], wordStops); i >= 0 {
			s.stop = at + i
		}
	}
	if s.stop == len(s.src) {
		return 0
	}
	return s.src[s.stop]
}

// brackets tells about a label that needs quotes, and writes it with them.
func (s *flowScan) brackets(node, open, in string, closes []string, what string) {
	l, _, _ := strings.Cut(in, "\n")
	end := labelEnd(l, closes)
	name := node + open
	if open == "|" {
		name = "-->|"
	}
	if end < 0 {
		s.tell(shown(name+l)+" has "+what, "put the label in quotes: "+name+`"…"`+closes[0])
		return
	}
	words := strings.TrimSpace(l[:end])
	if len(words) > 1 && words[0] == '"' && strings.HasSuffix(words, `"`) {
		words = words[1 : len(words)-1] // only spaces around the quotes were wrong
	}
	words = strings.ReplaceAll(words, `"`, "#quot;")
	s.tell(shown(name+l[:end])+closes[0]+" has "+what, "write "+name+`"`+words+`"`+closes[0])
}

// labelEnd is where the words of a label end, when its brackets are paired:
// at the first closing one that no opening one in the words belongs to.
func labelEnd(l string, closes []string) int {
	depth := 0
	for i := range len(l) {
		if depth == 0 {
			for _, c := range closes {
				if strings.HasPrefix(l[i:], c) {
					return i
				}
			}
		}
		switch l[i] {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			depth--
		}
	}
	return -1
}
