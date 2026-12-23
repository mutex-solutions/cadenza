package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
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
	if json.Unmarshal(b, &m) != nil || m == nil {
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		writeValue(w, "", v)
		return nil
	}
	if headline := headlineFor(m); headline != "" {
		fmt.Fprintln(w, headline)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if !shownInHeadline(m, k) && k != "next" {
			keys = append(keys, k)
		}
	}
	sort.SliceStable(keys, func(i, j int) bool {
		return keyRank(keys[i]) < keyRank(keys[j]) || keyRank(keys[i]) == keyRank(keys[j]) && keys[i] < keys[j]
	})
	width := 0
	for _, k := range keys {
		width = max(width, len(label(k)))
	}
	for _, k := range keys {
		writeField(w, label(k), width, m[k])
	}
	if next, ok := m["next"].(string); ok && next != "" {
		fmt.Fprintf(w, "\nNext: %s\n", sentence(next))
	}
	return nil
}

// headlineFor is the first line for the shapes a person meets most: pairing,
// setup, asking, logging out, a plain OK and the version.
func headlineFor(m map[string]any) string {
	switch {
	case m["paired"] != nil:
		return fmt.Sprintf("✓ Paired this computer as %v with %v.", m["paired"], m["server"])
	case m["logged_out"] != nil:
		return "✓ Logged out. This computer's pairing and session keys are gone."
	case m["installed"] != nil && m["guide"] != nil:
		return "✓ Installed the Cadenza guide for your agents."
	case m["question"] != nil && m["status"] == nil:
		return fmt.Sprintf("✓ Asked. Question %v is waiting for your human.", m["question"])
	case m["ok"] == true && len(m) == 1:
		return "✓ Done."
	case m["cadenza"] != nil && len(m) == 1:
		return fmt.Sprintf("cadenza %v", m["cadenza"])
	}
	return ""
}

func shownInHeadline(m map[string]any, k string) bool {
	switch {
	case m["paired"] != nil:
		return k == "paired" || k == "server"
	case m["logged_out"] != nil:
		return k == "logged_out"
	case m["question"] != nil && m["status"] == nil:
		return k == "question"
	case m["ok"] == true && len(m) == 1:
		return k == "ok"
	case m["cadenza"] != nil && len(m) == 1:
		return k == "cadenza"
	}
	return false
}

// keyRank puts identifiers and links first and long notes last.
func keyRank(k string) int {
	switch k {
	case "status", "id", "thread", "question", "title":
		return 0
	case "url":
		return 1
	case "note", "hermes", "problems":
		return 3
	}
	return 2
}

func label(k string) string {
	k = strings.ReplaceAll(k, "_", " ")
	switch k {
	case "url":
		return "Open"
	case "thread":
		return "Artifact"
	case "machine":
		return "This computer"
	case "cli":
		return "This CLI"
	}
	return strings.ToUpper(k[:1]) + k[1:]
}

func writeField(w io.Writer, name string, width int, v any) {
	switch t := v.(type) {
	case nil:
		return
	case string:
		if t == "" {
			return
		}
		fmt.Fprintf(w, "  %-*s  %s\n", width, name+":", t)
	case map[string]any:
		if len(t) == 0 {
			return
		}
		fmt.Fprintf(w, "  %s:\n", name)
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		inner := 0
		for _, k := range keys {
			inner = max(inner, len(k))
		}
		for _, k := range keys {
			fmt.Fprintf(w, "    %-*s  %s\n", inner, k, compact(t[k]))
		}
	case []any:
		if len(t) == 0 {
			fmt.Fprintf(w, "  %-*s  none\n", width, name+":")
			return
		}
		fmt.Fprintf(w, "  %s:\n", name)
		for _, item := range t {
			fmt.Fprintf(w, "    - %s\n", compact(item))
		}
	default:
		fmt.Fprintf(w, "  %-*s  %s\n", width, name+":", compact(t))
	}
}

// writeValue prints a value that isn't an object: a list one item per line.
func writeValue(w io.Writer, indent string, v any) {
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			fmt.Fprintln(w, indent+"Nothing yet.")
		}
		for _, item := range list {
			fmt.Fprintln(w, indent+"- "+compact(item))
		}
		return
	}
	fmt.Fprintln(w, indent+compact(v))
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
			parts = append(parts, k+"="+compact(t[k]))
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
	return stop(strings.ToUpper(s[:1]) + s[1:])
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
