package mcphttp_test

import (
	"strings"
	"sync"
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

// drawOn posts a drawing with the shape a1, and changes it over MCP.
func drawOn(t *testing.T) (artifact string, draw func(version int, part string, change any) (string, bool)) {
	e, srv, key := setup(t)
	p, err := e.Access.Authenticate(t.Context(), key)
	if err != nil {
		t.Fatal(err)
	}
	a := library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, Agent: "claude-code"}
	f := e.UploadAs(t, a, "plan.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"a1","type":"rectangle"}]}`))
	out, err := e.Library.Show(t.Context(), a, library.ShowInput{Title: "Plan", NewThread: true, RetryID: "plan", Attachments: []library.AttachmentInput{{File: &f}}})
	if err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, key)
	return out.ThreadID, func(version int, part string, change any) (string, bool) {
		return call(t, cs, "draw", map[string]any{"artifact": out.ThreadID, "base_version": version, part: []any{change}})
	}
}

// A wrong change says which shape and what to write instead.
func TestDrawOverMCPTeaches(t *testing.T) {
	_, draw := drawOn(t)
	for _, c := range []struct {
		part   string
		change any
		want   []string
	}{
		{"add", map[string]any{"id": "c", "type": "circle"}, []string{`"c"`, `"circle"`, `did you mean "ellipse"`, "rectangle, ellipse, diamond"}},
		{"set", map[string]any{"id": "nope", "x": 1}, []string{`no shape "nope"`, `"a1"`}},
		{"remove", "a2", []string{`no shape "a2"`, `"a1"`}},
		{"add", map[string]any{"id": "c", "type": "arrow", "start": "a1"}, []string{`"start"`, `"from" and "to"`}},
		{"add", map[string]any{"id": "c", "type": "arrow", "from": "a1", "to": "zz"}, []string{`arrow "c"`, `"to"`, `"zz"`, `"a1"`}},
		{"add", map[string]any{"id": "a1", "type": "ellipse"}, []string{`already a shape "a1"`, `"set"`}},
	} {
		got, refused := draw(1, c.part, c.change)
		for _, want := range c.want {
			if !refused || !strings.Contains(got, want) {
				t.Errorf("%s %v: %s lacks %s", c.part, c.change, got, want)
			}
		}
	}
}

// A repeated change is the version it made.
func TestDrawOverMCPRepeats(t *testing.T) {
	id, draw := drawOn(t)
	box := map[string]any{"type": "ellipse", "x": 300}
	first, refused := draw(1, "add", box)
	if again, no := draw(1, "add", box); refused || no || again != first {
		t.Errorf("the same change again: %s, after %s", again, first)
	}
	var together sync.WaitGroup
	answers := make([]string, 4)
	for i := range answers {
		together.Go(func() { answers[i], _ = draw(2, "set", map[string]any{"id": "a1", "x": 40}) })
	}
	together.Wait()
	for _, got := range answers {
		if got != answers[0] || !strings.Contains(got, `"version":3`) {
			t.Errorf("the same change four times at once: %q", answers)
		}
	}
	if got, no := draw(1, "add", map[string]any{"type": "ellipse", "x": 301}); !no || !strings.Contains(got, "is at version 3, not 1") || !strings.Contains(got, `call open with "artifact": "`+id) {
		t.Errorf("another change of an old version: %s", got)
	}
}

func TestPostOverMCPSaysWhatIsNotDrawn(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	post := func(data map[string]any) string {
		got, refused := call(t, cs, "post", map[string]any{"title": "Costs", "template": "data-report", "data": data})
		if refused {
			t.Fatal(got)
		}
		return got
	}
	data := map[string]any{"headline": []any{map[string]any{"label": "a", "value": 1}}, "findings": []any{"one"}, "chart": map[string]any{"mrak": "line", "encodng": map[string]any{}}}
	first := post(data)
	for _, want := range []string{"warnings", "mrak", "did you mean", "has no data", "new version to artifact t_"} {
		if !strings.Contains(first, want) {
			t.Errorf("missing %q in %s", want, first)
		}
	}
	if again := post(data); again != first {
		t.Errorf("the same post again: %s, after %s", again, first)
	}
	data["chart"] = map[string]any{"mark": "bar", "data": map[string]any{"values": []any{map[string]any{"x": "a", "y": 1}}}, "encoding": map[string]any{"x": map[string]any{"field": "x"}, "y": map[string]any{"field": "y"}}}
	if got := post(data); strings.Contains(got, "warnings") {
		t.Errorf("a chart that is drawn: %s", got)
	}
}
