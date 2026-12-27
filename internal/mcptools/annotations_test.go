// The hints clients see before they run a tool, locally and remotely.

package mcptools

import "testing"

func TestToolHints(t *testing.T) {
	type hints struct{ read, destructive, outside bool }
	for _, remote := range []bool{false, true} {
		want := map[string]hints{
			"people": {read: true}, "trace": {read: true},
			"list": {read: true}, "artifacts": {read: true}, "hosts": {read: true}, "templates": {read: true},
			"files": {read: remote}, // the local tool saves the files
			"draw":  {destructive: true}, "archive": {destructive: true}, "withdraw": {destructive: true}, "note-save": {destructive: true},
			"share": {outside: true}, "upload": {outside: true},
			"open": {}, "wait": {}, "inbox": {}, "post": {}, "ask": {}, "reply": {}, "done": {}, "comment": {}, "add-template": {},
		}
		cs, _ := connect(t, remote)
		res, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range res.Tools {
			a := tool.Annotations
			if a == nil || a.DestructiveHint == nil || a.OpenWorldHint == nil {
				t.Errorf("%s (remote=%v): missing hints", tool.Name, remote)
				continue
			}
			got := hints{a.ReadOnlyHint, *a.DestructiveHint, *a.OpenWorldHint}
			if expected, ok := want[tool.Name]; !ok || got != expected {
				t.Errorf("%s (remote=%v): got %+v, want %+v", tool.Name, remote, got, expected)
			}
		}
	}
}
