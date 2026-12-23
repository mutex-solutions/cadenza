// Check what an agent gets back when it opens a long Markdown note.

package e2e

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestOpenNote(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	body := strings.Repeat("Some text ", 8999) + "**Finish**"
	s.file("note.json", []byte(`{"body":"`+body+`"}`))
	show := s.mustCadenza("post", "--title", "Notes", "--summary", "**Brief**", "--template", "note", "--data", "@note.json")
	id := show["thread"].(string)
	for _, html := range []bool{false, true} {
		args := []string{"open", id}
		if html {
			args = append(args, "--html")
		}
		out, code := s.cadenza(args...)
		t.Logf("%d character note, html=%t: %d bytes", len(body), html, len(out))
		if code != spec.ExitOK || !strings.Contains(out, `"summary":"**Brief**"`) || !strings.Contains(out, `"md":"`+body+`"`) {
			t.Fatalf("open: exit %d or missing Markdown", code)
		}
		for _, field := range []string{`"summary_html":`, `"html":`} {
			if strings.Contains(out, field) != html {
				t.Errorf("open: want %s present = %t", field, html)
			}
		}
	}
}
