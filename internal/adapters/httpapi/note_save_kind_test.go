package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Only a note is written in this way: Mai may edit an agent's plan, which is to
// answer and approve it, and adds no version to it.
func TestASaveAddsNoVersionToAnAgentsWork(t *testing.T) {
	w := newTogether(t)
	x := w.work(t, true)
	w.place(t, w.ana, x.page, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	_, was, _ := w.view(t, x.page, w.anaToken, spec.ShowsAuthors)
	for who, token := range map[string]string{"mai": w.maiToken, "ana": w.anaToken} {
		code, out, e := w.save(t, x.page, token, spec.NoteSaveInput{BaseVersion: len(was.Posts), Body: "written over the agent's plan"})
		if code != 404 || e.Kind != string(kernel.KindNotFound) {
			t.Errorf("%s: %d %+v %+v", who, code, out, e)
		}
	}
	if _, now, _ := w.view(t, x.page, w.anaToken, spec.ShowsAuthors); len(now.Posts) != len(was.Posts) {
		t.Errorf("%d versions, had %d", len(now.Posts), len(was.Posts))
	}
}
