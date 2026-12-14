package sizecheck

import "bytes"

// blankTS returns a copy of TypeScript source with comments, string and
// regular-expression literals and the text of template literals replaced by
// spaces. Newlines stay, so offsets and line numbers still match the source,
// and the brackets left are the code's own.
//
// It is a scanner, not a parser: a quote that isn't closed on its line (an
// apostrophe in JSX text) is taken as plain text, which keeps the damage of a
// wrong guess to nothing.
func blankTS(src []byte) []byte {
	b := &blanker{src: src, out: bytes.Clone(src)}
	b.code(0, false)
	return b.out
}

type blanker struct {
	src, out []byte
	prev     int // index of the last significant code byte, or -1
}

// code scans code from i. Inside a template substitution it returns the index
// after the `}` that closes it; otherwise it returns len(src).
func (b *blanker) code(i int, inTemplate bool) int {
	depth := 0
	b.prev = -1
	for i < len(b.src) {
		if next, ok := b.literal(i); ok {
			i = next
			continue
		}
		switch c := b.src[i]; c {
		case '{':
			depth++
		case '}':
			if inTemplate && depth == 0 {
				return i + 1
			}
			depth--
		}
		if !isSpace(b.src[i]) {
			b.prev = i
		}
		i++
	}
	return i
}

// literal blanks the comment or literal starting at i, if there is one, and
// returns the offset after it.
func (b *blanker) literal(i int) (int, bool) {
	switch c := b.src[i]; {
	case c == '/' && b.at(i+1, '/'):
		return b.blankUntil(i, "\n", false), true
	case c == '/' && b.at(i+1, '*'):
		return b.blankUntil(i, "*/", true), true
	case c == '\'' || c == '"':
		return b.quoted(i, c), true
	case c == '`':
		return b.template(i), true
	case c == '/' && b.regexAllowed():
		return b.regex(i), true
	}
	return i, false
}

func (b *blanker) at(i int, c byte) bool { return i < len(b.src) && b.src[i] == c }

// blank replaces src[from:to] by spaces, keeping newlines.
func (b *blanker) blank(from, to int) {
	for k := from; k < to && k < len(b.out); k++ {
		if b.out[k] != '\n' {
			b.out[k] = ' '
		}
	}
}

// blankUntil blanks from i through the end marker (or to the end of the line
// for a line comment, keeping the newline).
func (b *blanker) blankUntil(i int, end string, inclusive bool) int {
	k := bytes.Index(b.src[i+2:], []byte(end))
	stop := len(b.src)
	if k >= 0 {
		stop = i + 2 + k
		if inclusive {
			stop += len(end)
		}
	}
	b.blank(i, stop)
	return stop
}

// quoted blanks a string literal that closes on its line.
func (b *blanker) quoted(i int, q byte) int {
	for k := i + 1; k < len(b.src); k++ {
		switch b.src[k] {
		case '\\':
			k++
		case '\n':
			b.prev = i
			return i + 1 // not a string: an apostrophe in text
		case q:
			b.blank(i, k+1)
			b.prev = k
			return k + 1
		}
	}
	return i + 1
}

// template blanks a template literal's text and scans its substitutions as
// code.
func (b *blanker) template(i int) int {
	k := i + 1
	for k < len(b.src) {
		switch {
		case b.src[k] == '\\':
			k += 2
		case b.src[k] == '`':
			b.blank(i, k+1)
			b.prev = k
			return k + 1
		case b.src[k] == '$' && b.at(k+1, '{'):
			b.blank(i, k)
			k = b.code(k+2, true)
			i = k // the braces stay; text resumes after the closing one
		default:
			k++
		}
	}
	b.blank(i, k)
	return k
}

// regexKeywords may come right before a regular-expression literal.
var regexKeywords = map[string]bool{"return": true, "typeof": true, "case": true, "in": true,
	"of": true, "void": true, "yield": true, "await": true, "else": true, "do": true}

// regexAllowed reports whether a `/` here starts a regular expression rather
// than a division, judging by the code before it.
func (b *blanker) regexAllowed() bool {
	if b.prev < 0 {
		return true
	}
	c := b.out[b.prev]
	if bytes.IndexByte([]byte("(,=:[!&|?{};+-*%~^"), c) >= 0 {
		return true
	}
	if isIdent(c) {
		start := b.prev
		for start > 0 && isIdent(b.out[start-1]) {
			start--
		}
		return regexKeywords[string(b.out[start:b.prev+1])]
	}
	return false
}

// regex blanks a regular-expression literal that closes on its line.
func (b *blanker) regex(i int) int {
	inClass := false
	for k := i + 1; k < len(b.src); k++ {
		switch c := b.src[k]; {
		case c == '\\':
			k++
		case c == '\n':
			b.prev = i
			return i + 1
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			b.blank(i, k+1)
			b.prev = k
			return k + 1
		}
	}
	return i + 1
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func isIdent(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
