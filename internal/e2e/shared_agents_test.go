package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// opensAllowed has the person's agent ask for an artifact, the person allow
// it, and answers what the agent then opens.
func (p *person) opensAllowed(id string) obj {
	p.t.Helper()
	if out, code := p.cadenza("open", id, "--reason", "Read it"); code != spec.ExitWaiting {
		p.t.Fatalf("open: exit %d: %s", code, out)
	}
	p.ok("POST", "/api/v1/access-requests/"+p.openRequest(id)+"/decide", obj{"decision": spec.DecisionAllow})
	return p.mustCadenza("open", id)
}

// What an agent hears about work its person was let into with Can edit: it
// adds no version to a drawing, and it saves a note's text.
func TestAgentsOnSharedWork(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		long.file("quay.excalidraw", []byte(`{"type":"excalidraw","elements":[{"id":"a1","type":"rectangle","x":0,"y":0,"width":80,"height":60}]}`))
		id := str(long.mustCadenza("post", "quay.excalidraw", "--title", "Quay"), "thread")
		long.lets(mai, id, "edit")
		mai.opensAllowed(id)
		mai.file("move.json", []byte(`{"set":[{"id":"a1","x":40}]}`))
		out, code := mai.cadenza("draw", id, "1", "move.json")
		if said := out + mai.stderr.String(); code != spec.ExitNotFound || !strings.Contains(said, "cadenza open "+id+" --edit") {
			t.Errorf("draw: exit %d: %s", code, said)
		}
		out, code = mai.cadenza("open", id, "--edit", "--reason", "Move the quay")
		if said := out + mai.stderr.String(); code == 0 || !strings.Contains(said, "belongs to @long, so agents can't add versions to it") {
			t.Errorf("asking to edit: exit %d: %s", code, said)
		}
		if long.versions(id) != 1 {
			t.Error("the drawing has a new version")
		}

		note := long.note("Offer")
		long.lets(mai, note, "edit")
		b, _ := json.Marshal(mai.opensAllowed(note))
		if !strings.Contains(string(b), `"can_save_note":true`) {
			t.Errorf("open lacks that the note can be saved: %s", b)
		}
		mai.mustCadenza("note-save", note, "1", "# Offer\n\nNine days.")
		if got := str(long.ok("GET", "/api/v1/artifacts/"+note+"/note", nil), "body"); !strings.Contains(got, "Nine days.") {
			t.Errorf("the note is %q", got)
		}
	})
}

// A wait that has more to wait for gives an answer once with --brief.
func TestABriefWaitAcrossRuns(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long := w.long
		x := long.posts("Checkout plan", "Dates.")
		first, second := long.asks(x, "Ship on Friday?"), long.asks(x, "Tell the shops?")
		long.ok("POST", "/api/v1/questions/"+first+"/answer", obj{"text": "Friday is fine"})
		wait := func() string {
			out, code := long.cadenza("wait", x.post, "--timeout", "1", "--brief")
			if code != spec.ExitStillOpen || strings.Contains(out, second) {
				t.Fatalf("exit %d: %s", code, out)
			}
			return out
		}
		if out := wait(); !strings.Contains(out, first) {
			t.Errorf("the new answer is missing: %s", out)
		}
		if out := wait(); strings.Contains(out, first) {
			t.Errorf("the same answer again: %s", out)
		}
	})
}
