// Plans too large for the checklist must still be reviewed in full.
package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

func TestPlanReviewFallsBackToMarkdown(t *testing.T) {
	for name, plan := range map[string]string{
		"goal":    strings.Repeat("a", template.MaxTextChars+1),
		"heading": "# " + strings.Repeat("b", planTitleLength+1) + "\nContext\n- go",
		"step":    "# Work\n- " + strings.Repeat("x", template.MaxTextChars+1),
		"count":   strings.Repeat("- step\n", template.MaxListItems+1),
	} {
		t.Run(name, func(t *testing.T) {
			a, _, _ := fakeApp(t)
			var in spec.ShowInput
			a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				defer r.Body.Close()
				must(t, json.NewDecoder(r.Body).Decode(&in))
				return agentResponse(`{"question":"q_1"}`), nil
			})}
			f, err := parseCommandFlags("plan-check", nil)
			must(t, err)
			_, err = a.postPlan(t.Context(), &client{a: a, server: "https://example.test"}, f, plan)
			must(t, err)
			var data struct{ Body string }
			must(t, json.Unmarshal(in.Attachments[0].Data, &data))
			if !in.Review || in.Attachments[0].Template != "note" || data.Body != plan {
				t.Fatal("missing full Markdown review")
			}
		})
	}
}

func TestPlanTooLargeBlocksBeforePosting(t *testing.T) {
	for _, n := range []int{template.MaxDocumentChars + 1, 1 << 20} {
		h := newCLIHarness(t)
		h.pair("https://example.test")
		var out, stderr bytes.Buffer
		a := h.app(&out, &stderr)
		a.Stdin = strings.NewReader(`{"tool_input":{"plan":"` + strings.Repeat("x", n) + `"}}`)
		calls := 0
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			return agentResponse(`{}`), nil
		})}
		code := a.Run([]string{"plan-check", "--timeout", "0"})
		if calls != 0 || code != spec.ExitPlanBlocked || !strings.Contains(stderr.String(), "shorten") {
			t.Errorf("%d characters: exit %d, %d requests: %s", n, code, calls, &stderr)
		}
	}
}
