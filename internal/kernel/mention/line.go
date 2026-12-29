package mention

import "strings"

// space is what Markdown takes for it; a no-break space is a letter there.
const space = " \t\r\n"

// line is a line of the source, read from the left. A tab fills up to the
// next column of four and can be taken in parts.
type line struct {
	text string
	src  int // where the line begins in the source
	at   int // what is read of text
	col  int
	pad  int // columns left of a tab that is read
	// farIn: four columns of space or more stood before its text, so it is not
	// the line under a table's head.
	farIn bool
}

func (l *line) rest() string { return l.text[l.at:] }

func (l *line) blank() bool { return strings.Trim(l.rest(), space) == "" }

// indent is how many columns of space come next.
func (l *line) indent() int {
	n := *l
	n.skip(4 * len(l.text))
	return n.col - n.pad - l.col + l.pad
}

// skip takes up to cols columns of space.
func (l *line) skip(cols int) {
	for cols > 0 {
		switch {
		case l.pad > 0:
			took := min(cols, l.pad)
			l.pad, cols = l.pad-took, cols-took
		case l.at < len(l.text) && l.text[l.at] == ' ':
			l.at, l.col, cols = l.at+1, l.col+1, cols-1
		case l.at < len(l.text) && l.text[l.at] == '\t':
			l.pad = 4 - l.col%4
			l.at, l.col = l.at+1, l.col+l.pad
		default:
			return
		}
	}
}

// quoteMark takes a ">" and the space after it.
func (l *line) quoteMark() bool {
	n := *l
	n.skip(n.indent())
	if l.indent() >= 4 || !strings.HasPrefix(n.rest(), ">") {
		return false
	}
	n.at, n.col = n.at+1, n.col+1
	n.skip(1)
	*l = n
	return true
}

// itemMark is the length of the "-" or "12." that begins a list item, or 0.
// Right before a Windows line end the server renderer takes it for a word.
func itemMark(s string) int {
	n := 0
	for n < len(s) && n < 9 && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	marks := "-+*"
	if n > 0 {
		marks = ".)"
	}
	if n >= len(s) || !strings.Contains(marks, s[n:n+1]) || n+1 < len(s) && !strings.Contains(" \t", s[n+1:n+2]) {
		return 0
	}
	return n + 1
}

// tabNext: a tab stands before the text, whole. The server renderer takes no
// list mark behind one; where a tab is read in part it does.
func (l *line) tabNext() bool {
	rest := l.rest()
	return strings.Contains(rest[:len(rest)-len(strings.TrimLeft(rest, " \t"))], "\t")
}

// otherList: l begins a list item with another mark. Under an item with
// nothing yet the server renderer takes it for a list beside it, not inside.
func (l *line) otherList(mark byte) bool {
	rest := strings.TrimLeft(l.rest(), " \t")
	n := itemMark(rest)
	return l.indent() < 4 && !l.tabNext() && n > 0 && rest[n-1] != mark
}

// fenceOf is the ``` or ~~~ that begins a code block.
func fenceOf(s string) string {
	for _, c := range []string{"`", "~"} {
		n := len(s) - len(strings.TrimLeft(s, c))
		if n >= 3 && (c == "~" || !strings.Contains(s[n:], "`")) {
			return s[:n]
		}
	}
	return ""
}

// isUnderline: the line under a heading.
func isUnderline(s string) bool {
	s = strings.TrimRight(s, " \t\r")
	return s != "" && (strings.Trim(s, "=") == "" || strings.Trim(s, "-") == "")
}

var withoutSpaces = strings.NewReplacer(" ", "", "\t", "", "\r", "")

// isRule: a line across the page, as "* * *".
func isRule(s string) bool {
	s = withoutSpaces.Replace(s)
	return len(s) >= 3 && strings.Contains("*-_", s[:1]) && strings.Trim(s, s[:1]) == ""
}
