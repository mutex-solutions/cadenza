package cli

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestSharedWritesExplainAnOlderServer(t *testing.T) {
	for _, args := range [][]string{{"comment", openID, "hello"}, {"note-save", openID, "2", "new"}} {
		t.Run(args[0], func(t *testing.T) {
			f := newFakeAPI(t)
			f.answer("GET /api/v1/version", spec.Version{Server: "0.3.9", API: 1, Features: []string{"give", "several-links"}})
			path := map[string]string{"comment": "comments", "note-save": "note"}[args[0]]
			route := "POST /api/v1/shared-artifacts/" + openID + "/" + path
			f.refuse(route, 404, "not_found", "no such API call: "+route, "")
			r := f.runText(args...)
			if n := f.called(route); n != 0 {
				t.Errorf("asked for a missing route %d times", n)
			}
			msg := strings.ToLower(r.errOut.String())
			advice := strings.Contains(msg, "old") || strings.Contains(msg, "updat") || strings.Contains(msg, "upgrad")
			if r.code == 0 || !strings.Contains(msg, "server") || !advice {
				t.Errorf("expected server update advice, got exit %d: %s", r.code, msg)
			}
		})
	}
}
