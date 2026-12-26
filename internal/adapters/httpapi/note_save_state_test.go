package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// What Mai saves changes no decision of Ana's: a note she archived stays in the
// archive, and one she took back from her agents is not given to them again.
func TestASaveKeepsANoteWhereTheOwnerPutIt(t *testing.T) {
	for name, put := range map[string]func(*testing.T, *together, string){
		"archived": func(t *testing.T, w *together, note string) {
			w.mustCall(t, "POST", "/api/v1/threads/"+note+"/status", w.anaToken, spec.ThreadStatusInput{Status: "archived"}, nil)
		},
		"taken back from agents": func(t *testing.T, w *together, note string) {
			w.mustCall(t, "POST", "/api/v1/artifacts/"+note+"/unpublish", w.anaToken, nil, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, note, _ := newSharedNote(t)
			put(t, w, note)
			_, was, _ := w.view(t, note, w.anaToken, spec.ShowsAuthors)
			if was.Thread.Status != "archived" && !was.Thread.Unpublished {
				t.Fatalf("the note is %+v", was.Thread)
			}
			if code, out, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's"}); code != 200 || out.Version != 2 {
				t.Fatalf("%d %+v %+v", code, out, e)
			}
			_, now, _ := w.view(t, note, w.anaToken, spec.ShowsAuthors)
			if now.Thread.Status != was.Thread.Status || now.Thread.Unpublished != was.Thread.Unpublished {
				t.Errorf("was %q, taken back %v; is %q, taken back %v", was.Thread.Status, was.Thread.Unpublished, now.Thread.Status, now.Thread.Unpublished)
			}
		})
	}
}
