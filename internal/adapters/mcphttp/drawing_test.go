package mcphttp_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const harbour = `{"type":"excalidraw","elements":[
	{"id":"a1","type":"rectangle","x":0,"y":0,"width":200,"height":80},
	{"id":"old1","type":"rectangle","x":230,"y":0,"width":200,"height":80}]}`

func postDrawing(t *testing.T, e *testkit.Env, a library.Actor, scene string) string {
	t.Helper()
	f := e.UploadAs(t, a, "plan.excalidraw", media.TypeOctetStream, []byte(scene))
	out, err := e.Library.Show(t.Context(), a, library.ShowInput{Title: "Harbour plan", NewThread: true, RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &f}}})
	if err != nil {
		t.Fatal(err)
	}
	return out.ThreadID
}

func openedDrawing(t *testing.T, out string, isErr bool) string {
	t.Helper()
	var got struct{ Drawing string }
	if err := json.Unmarshal([]byte(out), &got); isErr || err != nil {
		t.Fatalf("open: %s", out)
	}
	return got.Drawing
}

// The draw tool takes the ids from open, and a cloud agent has no other way
// to learn them.
func TestOpenListsTheShapesOfADrawingOverMCP(t *testing.T) {
	e, srv, key := setup(t)
	owner, _ := e.Owner(t)
	if _, err := e.Permission.SetLevel(t.Context(), owner, spec.LevelAllAgents); err != nil {
		t.Fatal(err)
	}
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	id := postDrawing(t, e, author, harbour)
	cs := connect(t, srv.URL, key)
	out, isErr := call(t, cs, "open", map[string]any{"artifact": id})
	want := "drawing · version 1 · 2 shapes · 430×80\na1 rectangle 0,0 200×80\nold1 rectangle 230,0 200×80\n"
	if got := openedDrawing(t, out, isErr); got != want {
		t.Fatalf("shapes of version 1: %q, want %q in %s", got, want, out)
	}
	_, err := e.Library.Draw(t.Context(), author, id, library.DrawInput{BaseVersion: 1, Remove: []string{"old1"},
		Add: []map[string]any{{"id": "b1", "type": "ellipse", "x": 320., "text": "Quay"}, {"id": "ar1", "type": "arrow", "from": "a1", "to": "b1"}}})
	if err != nil {
		t.Fatal(err)
	}
	out, isErr = call(t, cs, "open", map[string]any{"artifact": id})
	got := openedDrawing(t, out, isErr)
	for _, line := range []string{"drawing · version 2 · ", "\na1 rectangle 0,0 200×80\n", "\nb1 ellipse 320,0 160×80 \"Quay\"\n", "\nar1 arrow a1 -> b1\n"} {
		if !strings.Contains(got, line) {
			t.Errorf("version 2 lacks %q: %s", line, got)
		}
	}
	if strings.Contains(got, "old1") {
		t.Errorf("lists a removed shape: %s", got)
	}
}

// The list is part of an answer an agent reads whole, so it has an end.
func TestTheListOfShapesOverMCPHasAnEnd(t *testing.T) {
	e, srv, key := setup(t)
	owner, _ := e.Owner(t)
	if _, err := e.Permission.SetLevel(t.Context(), owner, spec.LevelAllAgents); err != nil {
		t.Fatal(err)
	}
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	var els []string
	for i := range 5000 {
		els = append(els, fmt.Sprintf(`{"id":"s%d","type":"text","text":"box %d"}`, i, i))
	}
	id := postDrawing(t, e, author, `{"type":"excalidraw","elements":[`+strings.Join(els, ",")+`]}`)
	out, isErr := call(t, connect(t, srv.URL, key), "open", map[string]any{"artifact": id})
	got := openedDrawing(t, out, isErr)
	if len(got) > 21_000 || !strings.Contains(got, "5000 shapes") || !strings.Contains(got, "\ns0 text ") || !strings.HasSuffix(got, " more shapes, not listed\n") {
		t.Errorf("%d bytes: %.120s … %s", len(got), got, got[max(0, len(got)-60):])
	}
}

// The agent of a person it is shared with reads the same list, and only once
// that person allowed it to read the drawing.
func TestOpenListsTheShapesOfASharedDrawingOverMCP(t *testing.T) {
	w := newSharedDrawing(t, librarydomain.RoleView)
	out, isErr := call(t, w.mcp, "open", map[string]any{"artifact": w.id})
	if isErr || strings.Contains(out, "a1") || !strings.Contains(out, `"status":"waiting"`) {
		t.Fatalf("before the person allowed it: %s", out)
	}
	w.allow(t)
	out, isErr = call(t, w.mcp, "open", map[string]any{"artifact": w.id})
	if got := openedDrawing(t, out, isErr); !strings.Contains(got, "\na1 rectangle 0,0 200×80\n") {
		t.Errorf("shapes of a shared drawing: %q in %s", got, out)
	}
}
