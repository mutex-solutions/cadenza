package librarydomain

import "testing"

func TestDraftFollowsRename(t *testing.T) {
	for _, tc := range []struct {
		title string
		want  bool
	}{{"Plan", true}, {"plan", false}, {"Plan ", false}, {"", false}} {
		if DraftFollowsRename(tc.title, "Plan") != tc.want {
			t.Errorf("draft %q follows Plan: want %t", tc.title, tc.want)
		}
	}
}
