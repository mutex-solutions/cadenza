package mention

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mention is one @name in a text.
type Mention struct {
	// Handle is the name without its @, written as handles are.
	Handle string
	// Start and End are the bytes of the text it fills, with the @.
	Start, End int
}

// The shape of a handle, as sharingdomain.CheckHandle has it.
const (
	handleMin = 2
	handleMax = 32
)

// Find returns the @names in markdown, in order, each as often as it is written.
func Find(markdown string) []Mention {
	if !strings.Contains(markdown, "@") {
		return nil
	}
	if strings.ContainsAny(markdown, "\v\f\x00") || strings.Count(markdown, "\r") != strings.Count(markdown, "\r\n") {
		return nil // Markdown readers disagree on what these are
	}
	if TooManyMarks(markdown) {
		return nil
	}
	blocks, defs := splitBlocks(markdown)
	var out []Mention
	for _, b := range blocks {
		if !strings.Contains(b.text, "@") {
			continue
		}
		rule := b.hasRule()
		found := scanInline(b.text, defs, rule, b.firstInItem && (b.columns == 0 || b.head > 0))
		table := len(b.text)
		if b.columns > 0 {
			table = b.from[b.head]
			found = b.inCells(found, defs)
		}
		if rule {
			found = outsideEmails(found, b.text, table)
		}
		for _, m := range found {
			m.Start, m.End = b.source(m.Start), b.source(m.End-1)+1
			out = append(out, m)
		}
	}
	return out
}

// outsideEmails drops the names before table that are the end of an email: a |
// that parts no cells can be a letter of one, as in "a|@mai.example".
func outsideEmails(found []Mention, text string, table int) []Mention {
	return slices.DeleteFunc(found, func(m Mention) bool {
		if m.Start >= table || !strings.Contains(m.Handle, ".") {
			return false
		}
		before := strings.TrimRight(text[:m.Start], nameMarks)
		word, ok := strings.CutSuffix(before, "|")
		r, _ := utf8.DecodeLastRuneInString(word)
		return ok && word != "" && !unicode.IsSpace(r)
	})
}

// inCells keeps the names that are also found when each table cell is read by
// itself: a code span ends with its cell.
func (b *block) inCells(found []Mention, defs labels) []Mention {
	alone := map[int]string{}
	for i, c := range b.cells() {
		for _, m := range scanInline(b.text[c.from:c.end], defs, false, i == 0 && b.firstInItem) {
			alone[m.Start+c.from] = m.Handle
		}
	}
	return slices.DeleteFunc(found, func(m Mention) bool { return alone[m.Start] != m.Handle })
}

// notNames are words written with an @ in code and its documentation. Left
// out of a code block by mistake, they still name nobody.
var notNames = words(`
	charset container counter-style font-face font-feature-values import keyframes layer media namespace starting-style supports
	apply extend forward include mixin tailwind
	abstract deprecated override param params return returns see since throws todo typedef
	ts-check ts-expect-error ts-ignore ts-nocheck
	autowired bean component entity interface nonnull nullable
	classmethod dataclass property staticmethod
	2x 3x`)

func words(list string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(list) {
		m[w] = true
	}
	return m
}

// Markdown can start an email link just after an underscore in a name.
// In @a_b!@example.org the reader sees b!@example.org as a link.
const mailLabel = `[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?`

var emailInName = regexp.MustCompile("^[a-z0-9_.-]{1,30}_[a-z0-9][a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]{0,63}@" +
	mailLabel + `(?:\.` + mailLabel + `)+(?:[^\w-]|$)`)

// nameAt reads the name after the @ at text[at]. italic is what
// stands open before it.
func nameAt(text string, at int, italic underscores, table bool) (Mention, bool) {
	end := at + 1
	for end < len(text) && isNameByte(text[end]) {
		end++
	}
	if !startsWord(text, at, table) || !endsWord(text[end:]) {
		return Mention{}, false
	}
	h := text[at+1 : end]
	if strings.Contains(h, "_") && emailInName.MatchString(text[at+1:]) {
		return Mention{}, false
	}
	if plain, marks := withoutEmphasis(h); italic.seen && marks > 0 {
		if marks > italic.open {
			return Mention{}, false // some may belong to the name
		}
		h = plain
	}
	h = strings.TrimRight(h, ".") // the end of a sentence
	for _, marks := range []string{"-_", "._", "_-", "_."} {
		if strings.Contains(h, marks) {
			return Mention{}, false // the _ can begin or end italic text
		}
	}
	return Mention{Handle: h, Start: at, End: at + 1 + len(h)}, isHandle(h) && !notNames[h]
}

func withoutEmphasis(h string) (string, int) {
	base := strings.TrimRight(h, "._-")
	tail := h[len(base):]
	if i := strings.IndexByte(tail, '_'); i >= 0 {
		return h[:len(base)+i], strings.Count(tail, "_")
	}
	return h, 0
}

// isNameByte takes capitals too, so @Override is one word that is no handle.
func isNameByte(c byte) bool {
	return isAlnum(c) || c == '.' || c == '-' || c == '_'
}

func isHandle(h string) bool {
	return len(h) >= handleMin && len(h) <= handleMax && isAlnum(h[0]) &&
		strings.ToLower(h) == h
}

// nameMarks can stand right before a name: brackets, bold, italic and struck text.
const nameMarks = "([{*_~"

// startsWord reports whether nothing but brackets and the marks of bold,
// italic and struck text stand between text[at] and the space before it,
// or the edge of its table cell.
func startsWord(text string, at int, table bool) bool {
	before := strings.TrimRight(text[:at], nameMarks)
	r, _ := utf8.DecodeLastRuneInString(before)
	return before == "" || unicode.IsSpace(r) || table && r == '|'
}

// endsWord reports whether a name can end before rest. It can't before what
// makes it a package (@types/node), an address (@mai@host, @mai:host), a call
// (@app.route("/")), a rule (@page {), an attribute (@click="x") or a robot
// (@name[bot]).
func endsWord(rest string) bool {
	r, size := utf8.DecodeRuneInString(rest)
	switch {
	case rest == "":
		return true
	case unicode.IsSpace(r):
		return !strings.HasPrefix(strings.TrimLeft(rest, " \t"), "{")
	case r == ':':
		next, _ := utf8.DecodeRuneInString(rest[size:])
		return len(rest) == size || unicode.IsSpace(next) || next == '*' || next == '_'
	case strings.ContainsRune("/\\@([{=+#$%&`^", r):
		return false
	}
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isAlnum(c byte) bool  { return isLetter(c) || c >= '0' && c <= '9' }

// MaxNames is how many new names of one text are looked up, the first ones in it.
const MaxNames = 200

// OnlyFirst says so to who wrote more.
var OnlyFirst = "only the first " + strconv.Itoa(MaxNames) + " new names in one text are. Name the others in another post or comment"

// Handles lists the distinct names in a message in reading order. A receipt
// can always repeat these, without storing names or looking up accounts.
func Handles(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range Find(text) {
		if !seen[m.Handle] {
			out = append(out, m.Handle)
			seen[m.Handle] = true
		}
	}
	return out
}

// Remember adds the names already present in a previous version to seen.
// Include raw words inside code, addresses and links: reformatting somebody
// else's words must not make them the editor's invitation. Only Find can
// identify a new mention.
func Remember(text string, seen map[string]bool) {
	for _, word := range Find(text) {
		seen[word.Handle] = true
	}
	for {
		_, rest, ok := strings.Cut(text, "@")
		if !ok {
			return
		}
		n := 0
		for n < len(rest) && isNameByte(rest[n]) {
			n++
		}
		raw := strings.TrimRight(rest[:n], ".")
		if isHandle(raw) {
			seen[raw] = true
		}
		// An underscore in code could become a closing emphasis mark.
		if plain, marks := withoutEmphasis(raw); marks > 0 {
			if h := strings.TrimRight(plain, "."); isHandle(h) {
				seen[h] = true
			}
		}
		text = rest[n:]
	}
}
