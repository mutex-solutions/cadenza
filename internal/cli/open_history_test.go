// Only the last version and the last question after it reach local callers.
package cli

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
)

func TestOpenRetainsOnlyLatestAndTrailingQuestion(t *testing.T) {
	a, _, _ := fakeApp(t)
	body := `{"posts":[{"seq":1},{"seq":2,"question_only":true},{"seq":3},` +
		`{"seq":4,"question_only":true},{"seq":5,"question_only":true}],` +
		`"extra":{"nested":[1]},"artifact":{"id":"t_1"},"can_edit":true,"version":3,` +
		`"decisions":[{"id":"r_1"}],"decisions_before":"earlier"}`
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return agentResponse(body), nil
	})}
	o := newOpener(&client{a: a, server: "https://example.test"}, 0, "")
	out, err := o.Read(t.Context(), "t_1")
	must(t, err)
	if len(out.Posts) != 2 || out.Posts[0].Seq != 3 || out.Posts[1].Seq != 5 {
		t.Errorf("retained %d posts, want version 3 and question 5", len(out.Posts))
	}
	if !out.CanEdit || out.Version != 3 || out.DecisionsBefore != "earlier" || len(out.Decisions) != 1 || out.Decisions[0].ID != "r_1" {
		t.Errorf("lost metadata: %+v", out)
	}
	if ack := mcptools.OpenedVersion(&out).Versions[0]; ack.ArtifactID != "t_1" || ack.Version != 5 {
		t.Errorf("acknowledged %+v", ack)
	}
	for _, body = range []string{body + `{}`, `{"posts":[{"seq":1}`, `{"posts":{}}`} {
		if _, err := o.Read(t.Context(), "t_1"); !kernel.Is(err, kernel.KindUnavailable) {
			t.Errorf("bad history: %v", err)
		}
	}
}
