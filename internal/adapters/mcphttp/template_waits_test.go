package mcphttp_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// A changed template waits for the owner. The agent hears it when it adds the
// change and when its post already needs it.
func TestAChangedTemplateSaysThatItWaits(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	weekly := func(example string, slots ...any) map[string]any {
		return map[string]any{"definition": map[string]any{"name": "weekly", "use_for": "A week", "guide": "Say it.",
			"slots": slots, "example": json.RawMessage(example)}}
	}
	done := map[string]any{"name": "done", "block": "text", "required": true}
	mood := map[string]any{"name": "mood", "block": "text"}
	if out, isErr := call(t, cs, "add-template", weekly(`{"done":"a"}`, done)); isErr || strings.Contains(out, "next") {
		t.Fatalf("a new template can be used at once: %s", out)
	}
	const waits = `version 2 of \"weekly\" waits until your human chooses it in Templates`
	out, isErr := call(t, cs, "add-template", weekly(`{"done":"a","mood":"b"}`, done, mood))
	if isErr || !strings.Contains(out, waits) {
		t.Fatalf("add-template: %s", out)
	}
	out, isErr = call(t, cs, "post", map[string]any{"title": "W", "template": "weekly", "data": map[string]any{"done": "a", "mood": "ok"}})
	if !isErr || !strings.Contains(out, `no slot "mood"`) || !strings.Contains(out, strings.ReplaceAll(waits, `\`, "")) {
		t.Fatalf("post: %s", out)
	}
}
