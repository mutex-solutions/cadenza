package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Diagrams and charts are drawn in the reader's browser. The server can't
// draw them, but it sees the mistakes agents often make, and says so: the
// agent would otherwise believe that its human sees a picture.

// maxUndrawn is how many mistakes one diagram or chart is told about.
const maxUndrawn = 4

// mistake is one thing that keeps a diagram or chart from being drawn. line
// counts from 1; 0 is the whole of it.
type mistake struct {
	line      int
	what, fix string
}

// Undrawn says what keeps the diagrams and charts of a post's view from being
// drawn, one sentence for each mistake. It names only what surely goes wrong:
// silence is no promise.
func Undrawn(view json.RawMessage) []string {
	if !bytes.Contains(view, []byte(`"diagram"`)) && !bytes.Contains(view, []byte(`"chart"`)) {
		return nil
	}
	var v View
	if json.Unmarshal(view, &v) != nil {
		return nil
	}
	var out []string
	for _, s := range v.Slots {
		value, ok := s.Value.(map[string]any)
		if !ok {
			continue
		}
		var found []mistake
		switch s.Block {
		case BlockDiagram:
			found = mermaidMistakes(text(value["mermaid"]))
		case BlockChart:
			found = chartMistakes(value)
		}
		for _, m := range found[:min(len(found), maxUndrawn)] {
			where := fmt.Sprintf("%s %q", s.Block, s.Name)
			if m.line > 0 {
				where += fmt.Sprintf(", line %d", m.line)
			}
			out = append(out, fmt.Sprintf("%s: %s; %s", where, m.what, m.fix))
		}
	}
	return out
}

// shown is a piece of an agent's text for a warning, on one line.
func shown(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if first := kernel.ClipChars(s, 80); first != s {
		return first + "…"
	}
	return s
}
