package keytest_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
)

// Only the owner plays. The server gets the seal from that caller, not from
// the examples. It must check its shape before learning its value.
func TestOwnerMustSendASealedString(t *testing.T) {
	story := keytest.StoryNamed("stopped during use").Client()
	v, id := example(story)
	for _, tc := range []struct {
		name   string
		values keytest.Values
		sealed any
		want   int
	}{
		{"string", keytest.Values{"id": v["id"]}, v["sealed"], http.StatusOK},
		{"list with example", v, []any{v["sealed"]}, http.StatusInternalServerError},
		{"list", keytest.Values{"id": v["id"]}, []any{v["sealed"]}, http.StatusInternalServerError},
		{"short", keytest.Values{"id": v["id"]}, "AA", http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := story.Server(tc.values, id.Public(), keytest.WhoOwner)
			status, _ := over(t, server)(keytest.Call{
				Method: http.MethodPost, Path: "/api/v1/key-requests/" + v["id"].(string) + "/answer",
				Send: map[string]any{"sealed": tc.sealed, "seen_warn": "no"},
			})
			if status != tc.want {
				t.Errorf("answer with %s: status %d, want %d", tc.name, status, tc.want)
			}
		})
	}
}
