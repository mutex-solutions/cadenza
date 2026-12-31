package template

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DiffLine is one line of a diff that a comment can point at.
type DiffLine struct {
	File string // "" in a diff of one file
	Line int    // in the new file; in the old one for a removed line
	Old  bool
	Text string
}

// DiffLines reads the diff in a block of a filled template's view; a block
// that is no diff has no lines.
func DiffLines(view []byte, block string) []DiffLine {
	var v struct {
		Slots []struct {
			Name  string
			Block Block
			Value json.RawMessage
		}
	}
	_ = json.Unmarshal(view, &v)
	for _, s := range v.Slots {
		var value struct{ Diff string }
		if s.Name == block && s.Block == BlockDiff && json.Unmarshal(s.Value, &value) == nil {
			return diffLines(value.Diff)
		}
	}
	return nil
}

var hunk = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// diffLines reads a unified diff as the viewer does (client/packages/viewer/src/diff.ts);
// both test testdata/diff-files.json.
func diffLines(diff string) (out []DiffLine) {
	var from, file string
	var oldN, newN, oldLeft, newLeft int
	files := map[string]bool{}
	for raw := range strings.SplitSeq(strings.TrimSuffix(diff, "\n"), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if oldLeft <= 0 && newLeft <= 0 {
			if m := hunk.FindStringSubmatch(line); m != nil {
				oldN, oldLeft, newN, newLeft = count(m[1]), count(m[2]), count(m[3]), count(m[4])
			} else if name, ok := strings.CutPrefix(line, "--- "); ok {
				from = diffPath(name)
			} else if name, ok := strings.CutPrefix(line, "+++ "); ok {
				file = diffFile(from, diffPath(name))
				files[file] = true
			}
			continue
		}
		switch text := line[min(1, len(line)):]; {
		case strings.HasPrefix(line, `\`):
		case strings.HasPrefix(line, "+"):
			out = append(out, DiffLine{file, newN, false, text})
			newN, newLeft = newN+1, newLeft-1
		case strings.HasPrefix(line, "-"):
			out = append(out, DiffLine{file, oldN, true, text})
			oldN, oldLeft = oldN+1, oldLeft-1
		default:
			out = append(out, DiffLine{file, newN, false, strings.TrimPrefix(line, " ")})
			oldN, newN, oldLeft, newLeft = oldN+1, newN+1, oldLeft-1, newLeft-1
		}
	}
	if len(files) < 2 {
		for i := range out {
			out[i].File = ""
		}
	}
	return out
}

// count is a number of a hunk's header: a length it leaves out is one.
func count(s string) int {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return n
}

// diffPath is the path in a header line, without the time some programs write
// after it. git puts one with letters outside ASCII in quotes.
func diffPath(s string) string {
	s, _, _ = strings.Cut(s, "\t")
	if plain, err := strconv.Unquote(s); err == nil && s[0] == '"' && utf8.ValidString(plain) {
		return plain
	}
	return s
}

// diffFile is the file a header names: by its new name, or by the old one when
// it was deleted, without the a/ and b/ git puts before them.
func diffFile(from, to string) string {
	const none = "/dev/null"
	a, isA := strings.CutPrefix(from, "a/")
	b, isB := strings.CutPrefix(to, "b/")
	if (isA || from == none) && (isB || to == none) {
		from, to = a, b
	}
	if to == none {
		return from
	}
	return to
}

// DiffFileOf is the file of the line a comment points at, "" where that isn't
// sure: the file the app named, if it has that line, else the only one whose
// line says the quote, else the only one with a line of that number.
func DiffFileOf(lines []DiffLine, at DiffLine) string {
	var has, says []string
	for _, l := range lines {
		if l.Line != at.Line || l.Old != at.Old {
			continue
		}
		if l.File == at.File {
			return l.File
		}
		has = append(has, l.File)
		// The apps keep the first 200 characters of a line, up to a whole one.
		if l.Text == at.Text || utf8.RuneCountInString(at.Text) >= 100 && strings.HasPrefix(l.Text, at.Text) {
			says = append(says, l.File)
		}
	}
	for _, files := range [][]string{says, has} {
		if files = slices.Compact(files); len(files) == 1 {
			return files[0]
		}
	}
	return ""
}
