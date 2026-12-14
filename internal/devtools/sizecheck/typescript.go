package sizecheck

import (
	"bytes"
	"regexp"
	"sort"
)

// tsFuncs returns the functions of a TypeScript file: function declarations,
// methods, function and arrow expressions assigned to a name or a property,
// default exports, and callbacks that no measured function contains (named
// after the call they are passed to). Other callbacks count toward the
// function that contains them.
func tsFuncs(src []byte) []fn {
	t := newTSText(blankTS(src))
	var named, anon []fn
	arrows := map[int]bool{}
	for open, closing := range t.match {
		if t.c[open] != '(' {
			continue
		}
		if f, arrow, ok := t.funcAt(open, closing); ok {
			if arrow >= 0 {
				arrows[arrow] = true
			}
			f.open = open
			if f.name != "" {
				named = append(named, f)
			} else if f.end > 0 {
				anon = append(anon, f)
			}
		}
	}
	named = append(named, t.bareArrows(arrows)...)
	out := append(named, t.topLevelCallbacks(named, anon)...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].start != out[j].start {
			return out[i].start < out[j].start
		}
		return out[i].name < out[j].name
	})
	return out
}

// tsText is blanked source with its bracket pairs and line starts.
type tsText struct {
	c     []byte
	match map[int]int // opening bracket → closing bracket
	lines []int       // offsets where each line starts
}

func newTSText(c []byte) *tsText {
	t := &tsText{c: c, match: map[int]int{}, lines: []int{0}}
	pairs := map[byte]byte{')': '(', ']': '[', '}': '{'}
	var stack []int
	for i, ch := range c {
		switch ch {
		case '\n':
			t.lines = append(t.lines, i+1)
		case '(', '[', '{':
			stack = append(stack, i)
		case ')', ']', '}':
			if n := len(stack); n > 0 && c[stack[n-1]] == pairs[ch] {
				t.match[stack[n-1]] = i
				stack = stack[:n-1]
			}
		}
	}
	return t
}

// line returns the 1-based line of an offset.
func (t *tsText) line(off int) int {
	return sort.Search(len(t.lines), func(i int) bool { return t.lines[i] > off })
}

// controlWords come before a parenthesis that is not a parameter list.
var controlWords = map[string]bool{"if": true, "for": true, "while": true, "switch": true,
	"catch": true, "with": true, "function": true, "return": true, "await": true, "super": true}

// funcAt decides whether the parentheses at open..closing are a parameter
// list. It returns the function, the offset of its `=>` (or -1), and whether
// it is a function at all.
func (t *tsText) funcAt(open, closing int) (fn, int, bool) {
	j := t.skipSpace(closing + 1)
	if j < len(t.c) && t.c[j] == ':' {
		j = t.skipReturnType(j + 1)
	}
	if j < 0 || j >= len(t.c) {
		return fn{}, -1, false
	}
	f := fn{start: t.line(open), args: countParams(t.c[open+1 : closing])}
	if bytes.HasPrefix(t.c[j:], []byte("=>")) {
		f.name = t.exprName(t.skipGenerics(open))
		f.end = t.bodyEnd(t.skipSpace(j + 2))
		return f, j, true
	}
	if t.c[j] != '{' {
		return fn{}, -1, false
	}
	word, start := t.wordBefore(t.skipGenerics(open))
	switch {
	case word == "function": // a function expression: named by what holds it
		f.name = t.exprName(start)
	case word == "" || controlWords[word]:
		return fn{}, -1, false
	default:
		f.name = word
	}
	f.end = t.bodyEnd(j)
	return f, -1, true
}

// bodyEnd returns the last line of a `{…}` body at i, or 0 for an expression
// body.
func (t *tsText) bodyEnd(i int) int {
	if i < len(t.c) && t.c[i] == '{' {
		if end, ok := t.match[i]; ok {
			return t.line(end)
		}
	}
	return 0
}

// maxReturnType bounds how far a return-type annotation is scanned.
const maxReturnType = 300

// skipReturnType skips a `: Type` annotation and returns the offset of the `{`
// or `=>` after it, or -1 if what follows the colon isn't a function body.
func (t *tsText) skipReturnType(i int) int {
	depth := 0
	for k := i; k < len(t.c) && k < i+maxReturnType; k++ {
		ch := t.c[k]
		if isArrow(t.c, k) {
			if depth == 0 {
				return k
			}
			k++ // a function type inside the annotation
			continue
		}
		if depth == 0 && ch == '{' && !t.typeLiteralAt(k) {
			return k
		}
		if depth == 0 && bytes.IndexByte([]byte(";,=\n"), ch) >= 0 {
			return -1
		}
		depth += bracketDelta(ch)
		if depth < 0 {
			return -1
		}
	}
	return -1
}

// isArrow reports whether an `=>` starts at k.
func isArrow(c []byte, k int) bool {
	return c[k] == '=' && k+1 < len(c) && c[k+1] == '>'
}

// typeLiteralAt reports whether the `{` at k opens an object type (after `:`,
// `|` or `&`) rather than a body.
func (t *tsText) typeLiteralAt(k int) bool {
	p := t.prevNonSpace(k - 1)
	return p >= 0 && bytes.IndexByte([]byte(":|&"), t.c[p]) >= 0
}

func (t *tsText) skipSpace(i int) int {
	for i < len(t.c) && isSpace(t.c[i]) {
		i++
	}
	return i
}

func (t *tsText) prevNonSpace(i int) int {
	for i >= 0 && isSpace(t.c[i]) {
		i--
	}
	return i
}

// skipGenerics steps back over `<…>` type parameters before a `(`; it returns
// the offset just before them.
func (t *tsText) skipGenerics(open int) int {
	p := t.prevNonSpace(open - 1)
	if p < 0 || t.c[p] != '>' {
		return open
	}
	depth := 0
	for k := p; k >= 0; k-- {
		switch t.c[k] {
		case '>':
			depth++
		case '<':
			depth--
			if depth == 0 {
				return k
			}
		}
	}
	return open
}

// wordBefore returns the identifier ending just before offset i (skipping
// spaces) and the offset where it starts.
func (t *tsText) wordBefore(i int) (string, int) {
	end := t.prevNonSpace(i - 1)
	start := end
	for start >= 0 && isIdent(t.c[start]) {
		start--
	}
	return string(t.c[start+1 : end+1]), start + 1
}

var (
	declName = regexp.MustCompile(`(?:const|let|var)\s+([A-Za-z_$][\w$]*)`)
	propName = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*(?::[^=]*)?$`)
)

// exprName names a function expression (arrow or `function`) that starts just
// after offset before, from what holds it: `const name = …`,
// `name = async …`, `name: …`, or `export default …` ("default"). A callback
// passed as an argument has no name.
func (t *tsText) exprName(before int) string {
	if word, start := t.wordBefore(before); word == "async" {
		before = start
	}
	if word, start := t.wordBefore(before); word == "default" {
		if w, _ := t.wordBefore(start); w == "export" {
			return "default"
		}
	}
	p := t.prevNonSpace(before - 1)
	if p < 1 {
		return ""
	}
	switch {
	case t.c[p] == ':':
		name, _ := t.wordBefore(p)
		return name
	case t.c[p] == '=' && bytes.IndexByte([]byte("=!<>"), t.c[p-1]) < 0:
		return t.assignedName(p)
	}
	return ""
}

// assignedName returns the name on the left of the `=` at eq, on its line.
func (t *tsText) assignedName(eq int) string {
	lineStart := t.lines[t.line(eq)-1]
	left := t.c[lineStart:eq]
	if m := declName.FindSubmatch(left); m != nil {
		return string(m[1])
	}
	if m := propName.FindSubmatch(left); m != nil {
		return string(m[1])
	}
	return ""
}

// bareArrows finds `name = x => …`: arrows with one unparenthesised
// parameter, skipping the `=>` offsets already claimed.
func (t *tsText) bareArrows(claimed map[int]bool) []fn {
	var out []fn
	for i := 0; i+1 < len(t.c); i++ {
		if t.c[i] != '=' || t.c[i+1] != '>' || claimed[i] {
			continue
		}
		param, start := t.wordBefore(i)
		if param == "" || controlWords[param] {
			continue
		}
		if word, s := t.wordBefore(start); word == "async" {
			start = s
		}
		p := t.prevNonSpace(start - 1)
		if p < 1 || t.c[p] != '=' {
			continue
		}
		if name := t.assignedName(p); name != "" {
			out = append(out, fn{name: name, start: t.line(i), end: t.bodyEnd(t.skipSpace(i + 2)), args: 1})
		}
	}
	return out
}
