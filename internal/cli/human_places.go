// What stands on a person's lines may come from somebody else: which of it is
// one line, how wide it gets, and what marks the rest.

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	// maxLabel is the longest name of a field, maxNamed of an id or a name in
	// a headline. The longest name moves the values of all the others.
	maxLabel = 60
	maxNamed = 200
	// maxCell is the widest a column gets that has another one after it.
	maxCell = 200
	// maxPlaces is how deep objects are written one below the other; what lies
	// deeper is one line of JSON.
	maxPlaces = 12
)

// level is where a value is written.
type level struct {
	indent string
	// others says that somebody else wrote what is here: their lines are
	// marked, as the server marks those of a reply's text.
	others bool
	// own is the field beside their name that holds the agent's own question.
	own string
}

func (p level) below() level { return level{indent: p.indent + "  ", others: p.others} }

func (p level) deep() bool { return len(p.indent) >= 2*maxPlaces }

// oneLine is text without a limit as it stands on one line.
func oneLine(s string) string { return kernel.OneLine(s, 0) }

// namesOnly are the fields that name something, which is always one line.
var namesOnly = map[string]bool{"id": true, "title": true, "name": true, "handle": true, "role": true, "status": true, "state": true, "kind": true,
	"from": true, "author": true, "agent": true, "machine": true, "shared_by": true, "notice": true, "access": true, "group": true, "key": true,
	"thread": true, "post": true, "artifact": true, "reply": true, "request": true, "url": true, "server": true, "server_version": true,
	"version": true, "template": true, "type": true, "block": true, "action": true, "path": true, "next_step": true}

// marked is text of somebody else with every line but the first marked; one
// that is already stays as it is.
func marked(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines[1:] {
		if !strings.HasPrefix(line, ">") {
			lines[i+1] = "> " + line
		}
	}
	return strings.Join(lines, "\n")
}

// asJSON is an object or a list as text; any other value stays.
func asJSON(v any) any {
	switch v.(type) {
	case map[string]any, []any:
		b, _ := json.Marshal(v)
		return string(b)
	}
	return v
}

// writeTable writes rows under a line of column names, what identifies a row
// first and its longest text last. It writes nothing and reports false when
// the table would be mostly space or cut off a path.
func writeTable(w io.Writer, indent string, rows []map[string]any) bool {
	widths, text := map[string]int{}, 0
	for _, row := range rows {
		for k, v := range row {
			n := utf8.RuneCountInString(scalar(k, v))
			if k == "path" && n > maxCell {
				return false
			}
			widths[k] = max(widths[k], utf8.RuneCountInString(innerLabel(k)), min(n, maxCell))
			text += n
		}
	}
	columns, across := make([]string, 0, len(widths)), 0
	for k, width := range widths {
		columns = append(columns, k)
		across += width + 2
	}
	if across*len(rows) > 8*text+(64<<10) {
		return false
	}
	sort.Slice(columns, func(i, j int) bool {
		if a, b := columnRank(columns[i]), columnRank(columns[j]); a != b {
			return a < b
		}
		return columns[i] < columns[j]
	})
	line := func(cell func(string) string) {
		var b strings.Builder
		for i, k := range columns {
			limit := maxCell
			if i == len(columns)-1 {
				limit = 0 // nothing stands after it, so it makes no other row wider
			}
			fmt.Fprintf(&b, "%-*s  ", widths[k], kernel.OneLine(cell(k), limit))
		}
		fmt.Fprintln(w, indent+strings.TrimRight(b.String(), " "))
	}
	line(innerLabel)
	for _, row := range rows {
		line(func(k string) string { return scalar(k, row[k]) })
	}
	return true
}

// inside is what a message repeats: a line break in it starts no line that
// reads as the message's own.
func inside(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\n    ")
}

// asWritten is text of this program, or of the agent's human, with lines of its own.
type asWritten string

// tell writes a message on stderr for a person or an agent that reads text.
// What it repeats may come from others, so every other message goes through it.
func (a *App) tell(format string, args ...any) {
	for i, arg := range args {
		switch v := arg.(type) {
		case asWritten, int, bool:
		case error:
			args[i] = inside(v.Error())
		default:
			args[i] = inside(fmt.Sprint(v))
		}
	}
	fmt.Fprintf(a.errText(), format, args...)
}
