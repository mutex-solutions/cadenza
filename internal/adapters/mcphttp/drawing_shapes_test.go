package mcphttp_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A cloud agent gets the same rules as the CLI: the shape is named, and a
// line needs no more than its id and type.
func TestDrawOverMCPNamesAShapeTheEditorCannotOpen(t *testing.T) {
	e, srv, key := setup(t)
	p, err := e.Access.Authenticate(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	a := library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, Agent: "claude-code"}
	f := e.UploadAs(t, a, "plan.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"ellipse"}]}`))
	out, err := e.Library.Show(t.Context(), a, library.ShowInput{Title: "Plan", NewThread: true, RetryID: "plan", Attachments: []library.AttachmentInput{{File: &f}}})
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, key)
	draw := func(version int, shape map[string]any) (string, bool) {
		return call(t, cs, "draw", map[string]any{"artifact": out.ThreadID, "base_version": version, "add": []any{shape}})
	}
	if got, refused := draw(1, map[string]any{"id": "p1", "type": "freedraw", "points": []any{[]any{0}}}); !refused || !strings.Contains(got, `"p1`) || !strings.Contains(got, "points") {
		t.Errorf("a bad point: %s", got)
	}
	if got, refused := draw(1, map[string]any{"id": "l1", "type": "line"}); refused {
		t.Errorf("a line with id and type: %s", got)
	}
}
