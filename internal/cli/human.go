package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// jsonOnly are the commands whose output a program reads, never a person:
// the plan-check hook answers Claude Code, mcp speaks the MCP protocol.
var jsonOnly = map[string]bool{"plan-check": true, "mcp": true}

// takeJSONFlag removes --json from args wherever it is before a --, after which
// everything is text, and reports whether it was there. Agents add it to every
// command; people leave it out.
func takeJSONFlag(args []string) ([]string, bool) {
	out := args[:0:0]
	found := false
	for i, a := range args {
		if a == "--" {
			return append(out, args[i:]...), found
		}
		if a == "--json" {
			found = true
			continue
		}
		out = append(out, a)
	}
	return out, found
}

// human writes v for a person: what happened, the details as aligned
// "label: value" lines, and the next step last. It reads the same value the
// --json output encodes, so the two never disagree.
func human(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var m map[string]any
	if decodeExact(b, &m) != nil || m == nil {
		var v any
		if err := decodeExact(b, &v); err != nil {
			return err
		}
		writeValue(w, "", v)
		return nil
	}
	if headline := headlineFor(m); headline != "" {
		fmt.Fprintln(w, headline)
	}
	rest := map[string]any{}
	for k, v := range m {
		_, nextStep := v.(string)
		if !shownInHeadline(m, k) && (k != "next" || !nextStep) {
			rest[k] = v
		}
	}
	writeFields(w, level{indent: "  "}, rest, func(k string) string { return label(k) + ":" })
	if next, ok := m["next"].(string); ok && next != "" {
		fmt.Fprintf(w, "\nNext: %s\n", sentence(oneLine(next)))
	}
	return nil
}

// decodeExact is json.Unmarshal that keeps numbers as they were written: a table
// can hold an account number no float has all digits of.
func decodeExact(b []byte, to any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return dec.Decode(to)
}

// headlineFor is the first line for the shapes a person meets most: pairing,
// setup, asking, logging out, a plain OK and the version.
func headlineFor(m map[string]any) string {
	switch {
	case m["paired"] != nil:
		return fmt.Sprintf("✓ Paired this computer as %s with %s.", named(m["paired"]), named(m["server"]))
	case m["logged_out"] != nil:
		return "✓ Logged out. This computer's pairing and session keys are gone."
	case m["installed"] != nil && m["guide"] != nil:
		return "✓ Installed the Cadenza guide for your agents."
	case m["question"] != nil && m["question_status"] != nil:
		return "✓ Posted before; nothing new was stored."
	case m["question"] != nil && m["status"] == nil:
		return fmt.Sprintf("✓ Asked. Question %s is waiting for your human.", named(m["question"]))
	case m["ok"] == true && len(m) == 1:
		return "✓ Done."
	case m["ok"] == true && m["thread"] != nil:
		return fmt.Sprintf("✓ Marked %q (%s) ready for review.", m["title"], named(m["thread"]))
	case m["cadenza"] != nil && len(m) == 1:
		return "cadenza " + named(m["cadenza"])
	}
	return ""
}

// named is an id or a name inside a headline.
func named(v any) string { return kernel.OneLine(compact(v), maxNamed) }

func shownInHeadline(m map[string]any, k string) bool {
	switch {
	case m["paired"] != nil:
		return k == "paired" || k == "server"
	case m["logged_out"] != nil:
		return k == "logged_out"
	case m["question"] != nil && m["status"] == nil && m["question_status"] == nil:
		return k == "question"
	case m["ok"] == true && (len(m) == 1 || m["thread"] != nil):
		return k == "ok" || k == "thread" || k == "title"
	case m["cadenza"] != nil && len(m) == 1:
		return k == "cadenza"
	}
	return false
}

// keyRank puts identifiers and links first and long notes last.
func keyRank(k string) int {
	switch k {
	case "notice":
		return -1
	case "status", "id", "thread", "question", "title":
		return 0
	case "url":
		return 1
	case "note", "hermes", "problems":
		return 3
	}
	return 2
}

// label names a field of what a command prints.
func label(k string) string {
	switch k {
	case "machine":
		return "This computer"
	case "cli":
		return "This CLI"
	case "opencode_plugin":
		return "OpenCode plugin"
	}
	return innerLabel(k)
}

// innerLabel names a field of something inside it, such as one artifact.
func innerLabel(k string) string {
	switch k {
	case "url":
		return "Open"
	case "thread":
		return "Artifact"
	case "threads":
		return "Artifacts"
	case "items":
		return "Replies"
	case "machine":
		return "Computer"
	}
	k = strings.ReplaceAll(k, "_", " ")
	return capital(kernel.OneLine(k, maxLabel))
}

// capital is s with a capital first letter.
func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || r == utf8.RuneError {
		return s
	}
	return strings.ToUpper(string(r)) + s[n:]
}

func innerName(k string) string { return innerLabel(k) + ":" }

// asIs is the name of a key that is itself a name, such as an agent's.
func asIs(k string) string { return kernel.OneLine(k, maxLabel) }

// writeFields writes an object, one "label: value" line per field with the
// values in one column; what is longer goes below its label.
func writeFields(w io.Writer, at level, m map[string]any, name func(string) string) {
	if from, _ := m["from"].(string); from != "" && !at.others {
		at.others, at.own = true, "question_text"
		if m["question_id"] != nil {
			at.own = "question" // an earlier answer names it so
		}
	}
	keys := make([]string, 0, len(m))
	width := 0
	for k, v := range m {
		if v == nil || v == "" || v == json.Number("0") && isTime(k) {
			continue
		}
		keys = append(keys, k)
		width = max(width, utf8.RuneCountInString(name(k)))
	}
	sort.Slice(keys, func(i, j int) bool {
		if a, b := keyRank(keys[i]), keyRank(keys[j]); a != b {
			return a < b
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		writeField(w, at, width, k, name(k), m[k])
	}
}

func writeField(w io.Writer, at level, width int, k, name string, v any) {
	below := at.below()
	if at.deep() {
		v = asJSON(v)
	}
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 {
			return
		}
		fmt.Fprintln(w, at.indent+name)
		if k == "installed" {
			writeFields(w, below, t, asIs)
			return
		}
		if k == "spot" {
			t = lineOfVersion(t)
		}
		writeFields(w, below, t, innerName)
	case []any:
		if len(t) == 0 {
			fmt.Fprintf(w, "%s%-*s  none\n", at.indent, width, name)
			return
		}
		fmt.Fprintln(w, at.indent+name)
		if k == "attachments" {
			writeAttachments(w, below, t)
			return
		}
		writeList(w, below, t)
	default:
		text := scalar(k, v)
		if namesOnly[k] {
			text = oneLine(text)
		}
		if strings.Contains(text, "\n") {
			fmt.Fprintln(w, at.indent+name)
			if at.others && k != at.own {
				text = marked(text)
			}
			writeLines(w, below.indent, text)
			return
		}
		fmt.Fprintf(w, "%s%-*s  %s\n", at.indent, width, name, text)
	}
}

// lineOfVersion is a spot with the version beside its line, "5 of version 1".
// One without a line keeps the version in a row of its own.
func lineOfVersion(spot map[string]any) map[string]any {
	line, _ := spot["line"].(json.Number)
	number, _ := spot["version"].(json.Number)
	version, _ := number.Int64()
	if line == "" || line == "0" || version == 0 {
		return spot
	}
	spot = maps.Clone(spot)
	spot["line"] = compact(line) + ofVersion(int(version))
	delete(spot, "version")
	return spot
}

// writeList writes a list: objects of plain values as a table, other objects
// one below the other, anything else one per line.
func writeList(w io.Writer, at level, list []any) {
	if rows, ok := plainRows(list); ok && writeTable(w, at.indent, rows) {
		return
	}
	for i, item := range list {
		if m, ok := item.(map[string]any); ok {
			if i > 0 {
				fmt.Fprintln(w)
			}
			writeFields(w, at, m, innerName)
			continue
		}
		writeItem(w, at.indent, compact(item))
	}
}

// writeItem writes one line of a list.
func writeItem(w io.Writer, indent, text string) { fmt.Fprintln(w, indent+"- "+oneLine(text)) }

// plainRows is the list as table rows, unless something in it needs more
// than a cell.
func plainRows(list []any) ([]map[string]any, bool) {
	rows := make([]map[string]any, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		for k, v := range m {
			switch t := v.(type) {
			case map[string]any, []any:
				return nil, false
			case string:
				if !namesOnly[k] && strings.Contains(t, "\n") {
					return nil, false
				}
			}
		}
		rows = append(rows, m)
	}
	return rows, true
}

func columnRank(k string) int {
	switch k {
	case "id", "name", "artifact":
		return 0
	case "status", "access", "kind":
		return 1
	case "updated_at":
		return 3
	case "title", "use_for", "text":
		return 4
	}
	return 2
}

// writeAttachments writes a version's parts: a file by name, a template by
// its words.
func writeAttachments(w io.Writer, at level, list []any) {
	indent := at.indent
	for _, item := range list {
		b, _ := json.Marshal(item)
		var a spec.AttachmentView
		if json.Unmarshal(b, &a) != nil {
			writeItem(w, indent, compact(item))
			continue
		}
		if a.File != nil {
			writeItem(w, indent, orDefault(a.File.Name, a.File.SHA256)+" ("+a.File.Shown().Type+")")
			continue
		}
		name := a.Template
		if name == template.LayoutName {
			name = "pages"
		} else if title := template.ViewTitle(a.Data); title != "" {
			name = title + " (" + name + ")"
		}
		writeItem(w, indent, name)
		text := template.ViewTextWithHTML(a.Data)
		if at.others {
			text = marked(text)
		}
		writeLines(w, at.below().indent, text)
	}
}

func writeLines(w io.Writer, indent, text string) {
	for line := range strings.SplitSeq(strings.TrimRight(text, "\n"), "\n") {
		fmt.Fprintln(w, strings.TrimRight(indent+line, " "))
	}
}

// isTime reports whether k holds a time in milliseconds; 0 is no time.
func isTime(k string) bool { return strings.HasSuffix(k, "_at") || k == "expires" }

// scalar is the value of field k on one line: a time as this computer's
// date and time, not milliseconds.
func scalar(k string, v any) string {
	if n, ok := v.(json.Number); ok && isTime(k) {
		if ms, err := n.Int64(); err == nil {
			return time.UnixMilli(ms).Format("2006-01-02 15:04")
		}
	}
	return compact(v)
}

// writeValue prints a value that isn't an object: a list one item per line.
func writeValue(w io.Writer, indent string, v any) {
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			fmt.Fprintln(w, indent+"Nothing yet.")
		}
		for _, item := range list {
			writeItem(w, indent, compact(item))
		}
		return
	}
	fmt.Fprintln(w, indent+oneLine(compact(v)))
}

// compact is a value on one line: objects as "key=value" pairs.
func compact(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		if t {
			return "yes"
		}
		return "no"
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+scalar(k, t[k]))
		}
		return strings.Join(parts, "  ")
	case nil:
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// sentence turns "run `cadenza setup` …" into "Run `cadenza setup` ….".
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	return stop(capital(s))
}

// errorSentence is sentence for an error message. One that starts with a
// name, such as a file the command was given, keeps it as it is: on most
// disks Sound.m4a is another file than sound.m4a.
func errorSentence(msg string, args []string) string {
	msg = strings.TrimSpace(msg)
	if startsWithName(msg, args) {
		return stop(msg)
	}
	return sentence(msg)
}

// startsWithName reports whether msg starts with one of the arguments (or
// the last part of its path), or with a word that is not a plain one.
func startsWithName(msg string, args []string) bool {
	for _, a := range args {
		for _, name := range []string{a, filepath.Base(a)} {
			if name != "" && strings.HasPrefix(msg, name+" ") {
				return true
			}
		}
	}
	first, _, _ := strings.Cut(msg, " ")
	return strings.ContainsFunc(first, func(r rune) bool { return r < 'a' || r > 'z' })
}

func stop(s string) string {
	if s != "" && !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}
