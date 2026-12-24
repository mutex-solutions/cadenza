package media

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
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

// secretRule finds one kind of secret. When group is set, only that
// capture group is the secret (the rest is context such as "password=").
type secretRule struct {
	name  string
	re    *regexp.Regexp
	group int
}

var secretRules = []secretRule{
	{"private-key", regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`), 0},
	{"aws-access-key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), 0},
	{"github-token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,})`), 0},
	{"slack-token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`), 0},
	{"api-key", regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}`), 0},
	{"cadenza-key", regexp.MustCompile(`\bcz_(?:mk|sk)_[A-Za-z0-9_-]{32,}`), 0},
	{"jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), 0},
	{"assignment", regexp.MustCompile(`(?i)(?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|secret[_-]?key|client[_-]?secret|auth[_-]?token)["']?\s*[:=]\s*["']?([^\s"',;<>]{8,})`), 1},
}

// ScanText returns the secret-looking spans in text, sorted by position.
// Overlapping spans are merged and keep the first rule's name.
func ScanText(text string) []Finding {
	var found []Finding
	for _, r := range secretRules {
		for _, m := range r.re.FindAllStringSubmatchIndex(text, -1) {
			s, e := m[2*r.group], m[2*r.group+1]
			if s >= 0 && e > s {
				found = append(found, Finding{Rule: r.name, Start: s, End: e})
			}
		}
	}
	return mergeFindings(found)
}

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
		b.WriteString("[redacted " + f.Rule + "]")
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
	if !json.Valid(data) {
		return data
	}
	var out []byte
	written, prevEnd, prev := 0, 0, ""
	for _, m := range jsonString.FindAllIndex(data, -1) {
		var text string
		if json.Unmarshal(data[m[0]:m[1]], &text) != nil {
			return data
		}
		found := ScanText(text)
		if string(bytes.TrimSpace(data[prevEnd:m[0]])) == ":" {
			found = mergeFindings(append(found, scanNamed(prev, text)...))
		}
		prev, prevEnd = text, m[1]
		if len(found) == 0 {
			continue
		}
		hidden, err := json.Marshal(redactSpans(text, found))
		if err != nil {
			return data
		}
		out = append(append(out, data[written:m[0]]...), hidden...)
		written = m[1]
	}
	return append(out, data[written:]...)
}

// scanNamed returns the secret-looking spans of value when read as
// "name: value".
func scanNamed(name, value string) []Finding {
	prefix := name + ": "
	if len(ScanText(prefix+"xxxxxxxx")) == 0 {
		return nil // most names mark nothing; don't scan a long value twice
	}
	var out []Finding
	for _, f := range ScanText(prefix + value) {
		if f.End > len(prefix) {
			out = append(out, Finding{Rule: f.Rule, Start: max(f.Start-len(prefix), 0), End: f.End - len(prefix)})
		}
	}
	return out
}
