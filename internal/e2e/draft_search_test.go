package e2e

import (
	"fmt"
	"net/url"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A note that is still being written is found by its words, and without a title
// it is called by its first line, as its first version will be.
func TestANewNoteIsFoundWhileItIsWritten(t *testing.T) {
	onEachDB(t, nil, func(t *testing.T, s *system) {
		s.api("POST", "/api/v1/drafts", spec.DraftInput{Body: "\n# Zebra1 ở Huế\nmilk", Live: true}, nil)
		s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Shopping", Body: "eggs\nbread"}, nil)
		s.api("POST", "/api/v1/drafts", spec.DraftInput{Body: "###"}, nil)
		var kept spec.DraftOutput
		s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Kept", Body: "Zebra2 with a version"}, &kept)
		s.api("POST", "/api/v1/drafts/"+kept.ID+"/publish", nil, nil)
		// rows are the title and the first line of each draft listed for a search.
		rows := func(q string) string {
			t.Helper()
			var list struct {
				Drafts []struct {
					Title string `json:"title"`
					First string `json:"first_line"`
				} `json:"drafts"`
				Searched bool `json:"searched"`
			}
			s.api("GET", "/api/v1/drafts?q="+url.QueryEscape(q), nil, &list)
			if list.Searched != (q != "") {
				t.Errorf("search %q: searched is %v", q, list.Searched)
			}
			return fmt.Sprintf("%q", list.Drafts)
		}
		for q, want := range map[string]string{
			"":             `[{"" ""} {"Shopping" ""} {"" "Zebra1 ở Huế"}]`,
			"zebra":        `[{"" "Zebra1 ở Huế"}]`,
			"MILK hue":     `[{"" "Zebra1 ở Huế"}]`,
			"shop bread":   `[{"Shopping" ""}]`,
			"zebra1 bread": `[]`,
			"%":            `[]`,
		} {
			if got := rows(q); got != want {
				t.Errorf("search %q: %s, want %s", q, got, want)
			}
		}
	})
}
