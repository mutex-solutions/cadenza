package template

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// labelShapes are the brackets around a node's label, longest first, with
// what closes each.
var labelShapes = []struct {
	open  string
	close []string
}{
	{"(((", []string{")))"}}, {"((", []string{"))"}}, {"([", []string{"])"}}, {"(-", []string{"-)"}}, {"(", []string{")"}},
	{"[[", []string{"]]"}}, {"[(", []string{")]"}}, {"[/", []string{"/]", `\]`}}, {`[\`, []string{`\]`, "/]"}}, {"[", []string{"]"}},
	{"{{", []string{"}}"}}, {"{", []string{"}"}}, {"|", []string{"|"}}, {">", []string{"]"}},
}

var (
	flowHeader = regexp.MustCompile(`^(?:flowchart|graph)[\w-]*[^\S\n]*([^\s;]*)`)
	flowLink   = regexp.MustCompile(`^(?:[xo<]?--+[->xo]|[xo<]?==+[=>xo]|[xo<]?-?\.+-[>xo]?|~~~+)`)
	flowText   = regexp.MustCompile(`^[xo<]?(?:--|==|-\.)`)
	flowTextTo = regexp.MustCompile(`--+[->xo]|==+[=>xo]|\.+-[>xo]?`)
	// flowOther starts a line that says how things look or what they do.
	flowOther = regexp.MustCompile(`^(?:style|linkStyle|classDef|class|click|accTitle|accDescr|direction)\b`)
	flowEnd   = regexp.MustCompile(`^end\b`)
	flowGroup = regexp.MustCompile(`^subgraph\b[^\S\n]*([^\n;]*)`)
	// flowPlainTitle is a title without quotes or brackets around it.
	flowPlainTitle = regexp.MustCompile(`^[^\["]*[(){}]`)
)

// flowScan reads a flowchart once, from left to right.
type flowScan struct {
	src    string
	at     int
	line   int
	fresh  bool   // at the start of a statement
	node   string // the node just read, "" after anything else
	spaced bool   // there is a space after node
	groups []mistake
	found  []mistake
	stop   int  // where the word goes on to that stopFrom looked at last
	looked bool // stop is known
}

func flowMistakes(body string, line int) []mistake {
	head := flowHeader.FindStringSubmatch(body)
	if head == nil {
		return nil
	}
	switch strings.TrimRight(head[1], ";") {
	case "", "TB", "TD", "BT", "LR", "RL", "BR", "<", ">", "^", "v":
	default:
		return []mistake{{line, "a flowchart has no direction " + shown(head[1]), "use TD, BT, LR or RL"}}
	}
	s := &flowScan{src: body, at: len(head[0]), line: line, fresh: true}
	for s.at < len(s.src) && len(s.found) < maxUndrawn {
		s.step()
	}
	return append(s.found, s.groups...)
}

func (s *flowScan) rest() string { return s.src[s.at:] }

// skip moves on by n bytes.
func (s *flowScan) skip(n int) {
	n = min(n, len(s.src)-s.at)
	s.line += strings.Count(s.src[s.at:s.at+n], "\n")
	s.at += n
}

// restOfLine is what is left of the line, without its end.
func (s *flowScan) restOfLine() string {
	l, _, _ := strings.Cut(s.rest(), "\n")
	return l
}

// tell notes a mistake and goes on with the next line.
func (s *flowScan) tell(what, fix string) {
	s.found = append(s.found, mistake{s.line, what, fix})
	s.skip(len(s.restOfLine()))
	s.node = ""
}

func (s *flowScan) step() {
	rest := s.rest()
	switch rest[0] {
	case '\n', ';':
		s.skip(1)
		s.fresh, s.node, s.spaced = true, "", false
		return
	case ' ', '\t':
		s.skip(1)
		s.spaced = true
		return
	}
	if s.fresh && s.statement(rest) {
		return
	}
	switch {
	case s.starts(rest):
		s.label()
	case !s.sign(rest):
		s.word(rest)
	}
	s.fresh, s.spaced = false, false
}

// starts says whether a label starts here.
func (s *flowScan) starts(rest string) bool {
	return strings.ContainsRune("[({|", rune(rest[0])) || rest[0] == '>' && s.node != "" && !s.spaced
}

// sign reads what is no word and no label, and says if it did.
func (s *flowScan) sign(rest string) bool {
	switch {
	case rest[0] == '"':
		s.quoted()
	case strings.HasPrefix(rest, "%%"):
		s.tell("a comment stands behind a statement", "give it a line of its own")
	case strings.HasPrefix(rest, "@{"):
		s.settings()
	case flowLink.MatchString(rest):
		s.skip(len(flowLink.FindString(rest)))
		s.node = ""
	case flowText.MatchString(rest):
		s.arrowText()
	case strings.HasPrefix(rest, "->"), strings.HasPrefix(rest, "=>"):
		s.tell("a flowchart has no arrow "+rest[:2], "write --> or ==>")
	default:
		return false
	}
	return true
}

// statement reads what only stands at the start of one, and says if it did.
func (s *flowScan) statement(rest string) bool {
	switch {
	case flowOther.MatchString(rest):
		if strings.HasPrefix(rest, "accDescr") && strings.Contains(s.restOfLine(), "{") {
			s.skip(strings.Index(rest+"}", "}") + 1)
		}
		s.skip(len(s.restOfLine()))
	case flowGroup.MatchString(rest):
		title := strings.TrimSpace(flowGroup.FindStringSubmatch(rest)[1])
		s.groups = append(s.groups, mistake{s.line, "subgraph " + shown(title) + " is never closed", `add a line with "end"`})
		if flowPlainTitle.MatchString(title) {
			s.tell("the title of this subgraph has brackets", `write subgraph s1["`+shown(title)+`"]`)
			return true
		}
		s.skip(len("subgraph"))
		if open := strings.IndexAny(title, `["`); open >= 0 {
			s.skip(strings.IndexAny(s.rest(), `["`))
			s.node = strings.TrimSpace(title[:open])
		} else {
			s.skip(len(s.restOfLine()))
		}
	case flowEnd.MatchString(rest) && endsHere(rest[len("end"):]):
		s.skip(len("end"))
		if len(s.groups) == 0 {
			s.tell(`this "end" closes nothing`, "leave it out")
			return true
		}
		s.groups = s.groups[:len(s.groups)-1]
	default:
		return false
	}
	s.fresh, s.spaced = false, false
	return true
}

func endsHere(after string) bool {
	after = strings.TrimLeft(after, " \t")
	return after == "" || after[0] == '\n' || after[0] == ';'
}

func (s *flowScan) quoted() {
	end := strings.IndexByte(s.src[s.at+1:], '"')
	if end < 0 {
		s.tell("a quote is never closed", `close it with "`)
		return
	}
	s.skip(end + 2)
	s.node = ""
}

// settings skips @{ … }, a node's shape and label.
func (s *flowScan) settings() {
	quote := false
	for i, c := range s.rest() {
		if c == '"' {
			quote = !quote
		}
		if c == '}' && !quote {
			s.skip(i + 1)
			s.node = ""
			return
		}
	}
	s.tell(`"@{" is never closed`, `close it with "}"`)
}

// arrowText reads the words in A -- words --> B.
func (s *flowScan) arrowText() {
	start := len(flowText.FindString(s.rest()))
	l := s.restOfLine()
	if q := strings.TrimLeft(l[start:], " \t"); strings.HasPrefix(q, `"`) {
		start = len(l) - len(q) + 2 + strings.IndexByte(q[1:], '"') // an arrow in quotes ends nothing
	}
	to := flowTextTo.FindStringIndex(l[start:])
	if to == nil {
		s.tell("the arrow in "+shown(l)+" is not finished", "write -->, or -->|words| with words on it")
		return
	}
	s.skip(start + to[1])
	s.node = ""
}

// word reads a node's id, or skips a character that starts none.
func (s *flowScan) word(rest string) {
	n := idLength(rest)
	if n == 0 {
		_, size := utf8.DecodeRuneInString(rest)
		s.skip(size)
		s.node = ""
		return
	}
	id := rest[:n]
	if strings.HasPrefix(rest[n:], "@") && !strings.HasPrefix(rest[n:], "@{") {
		s.skip(n + 1) // the id of an arrow: e1@-->
		s.node = ""
		return
	}
	if id == "end" {
		s.tell(`"end" can't be the id of a node`, `write End, or an id with a label: e1["end"]`)
		return
	}
	if s.node != "" && s.spaced {
		s.tell("there is a space in the id "+shown(s.node+" "+id), `give it a short id and a label: n1["`+shown(s.node+" "+id)+`"]`)
		return
	}
	s.skip(n)
	s.node = id
	if strings.HasPrefix(s.rest(), ":::") {
		s.skip(len(":::"))
		s.skip(idLength(s.rest()))
		s.node = ""
	}
}

// idLength is how many bytes of s a node's id takes. A hyphen belongs to it
// unless an arrow starts there.
func idLength(s string) int {
	for i, r := range s {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		if i > 0 && strings.ContainsRune("!#$%&'*+.`?\\/", r) {
			continue
		}
		if r == '-' && i > 0 && i+1 < len(s) && !strings.ContainsRune("->. \n;", rune(s[i+1])) {
			continue
		}
		return i
	}
	return len(s)
}
