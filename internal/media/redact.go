package media

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Secret scanning: the CLI hides secret-looking text in what it
// shows and the MCP tools do the same. The rule list is small on purpose; it
// catches the common mistakes, not every possible secret.

// Finding is one secret-looking span in a text. Start and End are byte
// offsets of the secret value itself (for assignments, only the value).
type Finding struct {
	Rule  string
	Start int
	End   int
}

// secretRule finds one kind of secret. When group is set, only the first matched
// capture group from there is the secret (the rest is context such as "password=").
type secretRule struct {
	name  string
	re    *regexp.Regexp
	group int
	// may is a quick look: false only where re finds nothing. Most text has no
	// secret, and the expressions are slow on long ones.
	may func(text string) bool
}

// is stands between the name and the value of the rule "assignment".
const is = `["']?\s*[:=]\s*`

const recoveryRule = "recovery-code"

var secretRules = []secretRule{
	{"private-key", regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`), 0, hasAny("PRIVATE KEY-----")},
	{"aws-access-key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), 0, hasAny("AKIA", "ASIA")},
	{"github-token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,})`), 0, hasAny("ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_")},
	{"slack-token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`), 0, hasAny("xox")},
	{"api-key", regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}`), 0, hasAny("sk-")},
	// Keys and sign-in tokens. Not cz_in_, cz_inv_ and cz_join_: people pass invitations on.
	{"cadenza-key", regexp.MustCompile(`\bcz_(?:mk|sk|hk|ws|at|rt|ck|setup)_[A-Za-z0-9_-]{32,}`), 0, hasAny("cz_")},
	// A code to sign in with when nothing else works, as access.newRecoveryCode groups it.
	{recoveryRule, regexp.MustCompile(`(?:^|[^A-Za-z0-9-])([a-z2-7]{5}(?:-[a-z2-7]{5}){3}-[a-z2-7]{6})\b`), 1, mayRecover},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), 0, hasAny("eyJ")},
	// Only a password can be a phrase. After the other names a quoted sentence is one to read.
	{"assignment", regexp.MustCompile(`(?i)(?:(?:password|passwd|pwd)` + is + `(?:"([^"\r\n]{8,})"|'([^'\r\n]{8,})')|` +
		`(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|secret[_-]?key|client[_-]?secret|auth[_-]?token)` + is +
		`(?:"([^"\s]{8,})"|'([^'\s]{8,})'|["']?(\[redacted [^\]\r\n]+\][^\s"',;<>]*|[^\s"',;<>]{8,})))`), 1, mayAssign},
}

func hasAny(parts ...string) func(string) bool {
	return func(text string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(text, p) })
	}
}

// mayRecover looks for four dashes as far apart as in a recovery code.
func mayRecover(text string) bool {
	for i := 0; i+18 < len(text); i++ {
		n := strings.IndexByte(text[i:len(text)-18], '-')
		if n < 0 {
			return false
		}
		i += n
		if text[i+6] == '-' && text[i+12] == '-' && text[i+18] == '-' {
			return true
		}
	}
	return false
}

// onlyLetters is true of words with dashes between them, as in the address of
// an article. Of 200 recovery codes one has no digit.
func onlyLetters(span string) bool { return !strings.ContainsAny(span, "234567") }

// secretWords end the names the rule "assignment" knows.
var secretWords = []string{"password", "passwd", "pwd", "secret", "token", "key"}

// mayAssign looks for a : or = right after one of secretWords, with the quote
// and spaces the rule allows between them.
func mayAssign(text string) bool {
	if strings.ContainsAny(text, "\u017f\u212a") {
		return true // the two letters beyond ASCII that match s and k
	}
	for i := 0; ; i++ {
		n := strings.IndexAny(text[i:], ":=")
		if n < 0 {
			return false
		}
		i += n
		name := strings.TrimRight(text[:i], " \t\n\f\r\"'")
		for _, w := range secretWords {
			if len(name) >= len(w) && strings.EqualFold(name[len(name)-len(w):], w) {
				return true
			}
		}
	}
}

// ScanText returns the secret-looking spans in text, sorted by position.
// Overlapping spans are merged and keep the first rule's name.
func ScanText(text string) []Finding {
	var found []Finding
	for _, r := range secretRules {
		if !r.may(text) {
			continue
		}
		for _, m := range r.re.FindAllStringSubmatchIndex(text, -1) {
			for i := 2 * r.group; i < len(m); i += 2 {
				s, e := m[i], m[i+1]
				if s < 0 {
					continue
				}
				if e > s && !hiddenMarker(text[s:e]) && (r.name != recoveryRule || !onlyLetters(text[s:e])) {
					found = append(found, Finding{Rule: r.name, Start: s, End: e})
				}
				break
			}
		}
	}
	return mergeFindings(found)
}

// hiddenMarker reports whether text is the exact replacement for a known rule,
// at the most with the end of a sentence behind it: only that is hidden already.
func hiddenMarker(text string) bool {
	return slices.ContainsFunc(secretRules, func(r secretRule) bool {
		rest, ok := strings.CutPrefix(text, hidden(r.name))
		return ok && strings.Trim(rest, ".:!?)]}*_`") == ""
	})
}

func hidden(rule string) string { return "[redacted " + rule + "]" }

// mergeFindings sorts found by position and merges overlapping spans.
func mergeFindings(found []Finding) []Finding {
	sort.SliceStable(found, func(i, j int) bool { return found[i].Start < found[j].Start })
	var out []Finding
	for _, f := range found {
		if n := len(out); n > 0 && f.Start < out[n-1].End {
			out[n-1].End = max(out[n-1].End, f.End)
			continue
		}
		out = append(out, f)
	}
	return out
}

// Redact replaces every secret-looking span with "[redacted <rule>]".
func Redact(text string) string { return redactSpans(text, ScanText(text)) }

func redactSpans(text string, found []Finding) string {
	if len(found) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, f := range found {
		b.WriteString(text[last:f.Start])
		b.WriteString(hidden(f.Rule))
		last = f.End
	}
	b.WriteString(text[last:])
	return b.String()
}

// RedactAll returns a copy of texts with every secret-looking span redacted.
func RedactAll(texts []string) []string {
	if len(texts) == 0 {
		return texts
	}
	out := make([]string, len(texts))
	for i, text := range texts {
		out[i] = Redact(text)
	}
	return out
}

// jsonString matches each string of a valid JSON document, names included.
var jsonString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// RedactJSON hides secret-looking text in the strings of a JSON document. It
// looks at the text a string stands for, not at its escaped form, and at a
// value together with its name, as in {"password": "…"}. All else, such as
// numbers and the order of names, stays byte for byte as it was. Text that is
// not valid JSON is returned unchanged. Each string is read alone: of a private
// key split over several strings, only the one with its BEGIN line is hidden.
func RedactJSON(data json.RawMessage) json.RawMessage {
	// With no escapes, each string and every name followed by a colon
	// is visible verbatim. Avoid decoding every field of an ordinary post.
	if !bytes.ContainsRune(data, '\\') {
		raw := string(data)
		if !slices.ContainsFunc(secretRules, func(r secretRule) bool { return r.may(raw) }) {
			return data
		}
	}
	if !json.Valid(data) {
		return data
	}
	var out []byte
	written := 0
	ok := eachSecretString(data, func(start, end int, text string, found []Finding) bool {
		hidden, err := json.Marshal(redactSpans(text, found))
		if err != nil {
			return false
		}
		out = append(append(out, data[written:start]...), hidden...)
		written = end
		return true
	})
	if !ok {
		return data
	}
	return append(out, data[written:]...)
}

// eachSecretString calls fn for every string of valid JSON with secret-looking
// spans: where it stands in data, its text and the spans in that. It is false
// when fn is, which ends it.
func eachSecretString(data json.RawMessage, fn func(start, end int, text string, found []Finding) bool) bool {
	prevEnd, prev := 0, ""
	for _, m := range jsonString.FindAllIndex(data, -1) {
		var text string
		if json.Unmarshal(data[m[0]:m[1]], &text) != nil {
			return false
		}
		found := ScanText(text)
		if string(bytes.TrimSpace(data[prevEnd:m[0]])) == ":" {
			found = mergeFindings(append(found, scanNamed(prev, text)...))
		}
		prev, prevEnd = text, m[1]
		if len(found) > 0 && !fn(m[0], m[1], text, found) {
			return false
		}
	}
	return true
}

// FirstSecret is the rule of the first secret-looking span in text, "" for
// none. What Redact put in place of a secret is none.
func FirstSecret(text string) string { return firstRule(ScanText(text)) }

// FirstSecretInJSON is FirstSecret for the strings of a JSON document, read as
// RedactJSON does.
func FirstSecretInJSON(data json.RawMessage) string {
	if !json.Valid(data) {
		return FirstSecret(string(data))
	}
	rule := ""
	eachSecretString(data, func(_, _ int, _ string, found []Finding) bool {
		rule = firstRule(found)
		return false
	})
	return rule
}

func firstRule(found []Finding) string {
	if len(found) == 0 {
		return ""
	}
	return found[0].Rule
}

// passwordName matches a name whose value is a password, which can be a phrase.
var passwordName = regexp.MustCompile(`(?i)(?:password|passwd|pwd)["']?\s*$`)

// firstLine is the first line of value that has words, if it is long enough
// for a secret and not hidden already.
func firstLine(value string) (Finding, bool) {
	start := len(value) - len(strings.TrimLeftFunc(value, unicode.IsSpace))
	line, _, _ := strings.Cut(value[start:], "\n")
	line = strings.TrimSpace(line)
	return Finding{Rule: "assignment", Start: start, End: start + len(line)}, utf8.RuneCountInString(line) >= 8 && !hiddenMarker(line)
}

// scanNamed returns the secret-looking spans of value when read as
// "name: value": of a password its whole first line.
func scanNamed(name, value string) []Finding {
	prefix := name + ": "
	if len(ScanText(prefix+"xxxxxxxx")) == 0 {
		return nil // most names mark nothing; don't scan a long value twice
	}
	var out []Finding
	if passwordName.MatchString(name) {
		if line, ok := firstLine(value); ok {
			out = append(out, line)
		}
	}
	for _, f := range ScanText(prefix + value) {
		if f.End > len(prefix) {
			out = append(out, Finding{Rule: f.Rule, Start: max(f.Start-len(prefix), 0), End: f.End - len(prefix)})
		}
	}
	return out
}
