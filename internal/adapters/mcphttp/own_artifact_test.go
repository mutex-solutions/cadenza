package mcphttp_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCommentOnYourOwnArtifactNamesTheTool(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	out, _ := call(t, cs, "post", map[string]any{"title": "T", "template": "note", "data": map[string]any{"body": "a"}})
	var post struct{ Thread string }
	if err := json.Unmarshal([]byte(out), &post); err != nil || post.Thread == "" {
		t.Fatalf("%v %s", err, out)
	}
	for tool, args := range map[string]map[string]any{"comment": {"text": "hi"}, "note-save": {"base_version": 1, "body": "new"}} {
		args["artifact"] = post.Thread
		out, isErr := call(t, cs, tool, args)
		if !isErr || !strings.Contains(out, "is your own") || !strings.Contains(out, `add a version with post and "thread_id": "`+post.Thread+`"; answer a comment on it with the reply tool`) {
			t.Errorf("%s: %s", tool, out)
		}
	}
}
