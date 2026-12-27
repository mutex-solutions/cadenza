package mcphttp_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// The decision template reads like a question and asks nobody. The post says
// so, also when it is sent again; one that asks says nothing.
func TestADecisionPostedAloneSaysNobodyWasAsked(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	decision := func(more map[string]any) map[string]any {
		in := map[string]any{"title": "Remove the old API", "template": "decision", "data": map[string]any{"what": "Remove v1?", "why": "No calls"}}
		for k, v := range more {
			in[k] = v
		}
		return in
	}
	for _, when := range []string{"first", "again"} {
		out, isErr := call(t, cs, "post", decision(nil))
		var post struct {
			Post     string
			Warnings []string
		}
		if err := json.Unmarshal([]byte(out), &post); err != nil || isErr {
			t.Fatalf("%v %s", err, out)
		}
		if w := strings.Join(post.Warnings, ""); !strings.HasPrefix(w, "nobody was asked") || !strings.Contains(w, `call ask with "post_id": "`+post.Post+`"`) {
			t.Errorf("%s: %s", when, out)
		}
	}
	for _, asks := range []map[string]any{{"review": true}, {"questions": []any{map[string]any{"text": "Go?"}}}} {
		if out, isErr := call(t, cs, "post", decision(asks)); isErr || strings.Contains(out, "nobody was asked") {
			t.Errorf("%v: %s", asks, out)
		}
	}
	if out, isErr := call(t, cs, "ask", map[string]any{"text": "Go?", "why": "w", "if_yes": "y", "if_no": "n"}); isErr || strings.Contains(out, "nobody") {
		t.Errorf("ask: %s", out)
	}
}
