package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A save without the text is a mistake of the app and clears nothing; empty
// text is what somebody who deletes everything saves.
func TestASaveNeedsTheText(t *testing.T) {
	w, note, _ := newSharedNote(t)
	path := "/api/v1/artifacts/" + note + "/note"
	for _, in := range []string{`{"base_version":1}`, `{"base_version":1,"body":null}`} {
		res := w.answerTo(t, "POST", path, w.maiToken, in)
		if got := w.text(t, note, w.maiToken); !strings.HasPrefix(res, "400") || got.Version != 1 {
			t.Errorf("%s: %s, and the note is %+v", in, res, got)
		}
	}
	res := w.answerTo(t, "POST", path, w.maiToken, `{"base_version":1,"body":""}`)
	if got := w.text(t, note, w.maiToken); !strings.HasPrefix(res, "200") || got.Version != 2 || got.Body != "" {
		t.Errorf("empty text: %s, and the note is %+v", res, got)
	}
}

// A save by Ana that is refused changes nothing: what she is still writing in
// another window does not become a version Mai can read.
func TestARefusedSaveOfTheOwnerShowsNoDraft(t *testing.T) {
	w, note, _ := newSharedNote(t)
	w.mustCall(t, "POST", "/api/v1/drafts", w.anaToken, spec.DraftInput{ArtifactID: note, BaseVersion: 1, Title: "Trip", Body: "still writing", Live: true, Revision: new(int64)}, nil)
	code, _, e := w.save(t, note, w.anaToken, spec.NoteSaveInput{BaseVersion: 1, Body: "another window"})
	if code != 409 || e.Reason != kernel.ReasonWriting || !strings.EqualFold(e.Message, "you are writing in this canvas in another window") {
		t.Errorf("%d %+v", code, e)
	}
	if got := w.text(t, note, w.maiToken); got.Version != 1 {
		t.Errorf("mai reads %+v", got)
	}
}

// One picture used twice, each time with a name and a size of its own, stays as
// it was saved: the same save again is the same version, and so is what the
// app read back.
func TestAPictureUsedTwiceKeepsBothNames(t *testing.T) {
	w, note, _ := newSharedNote(t)
	one := w.picture(t, w.maiToken, "picture")
	two := one
	two.Name, two.Width, two.Height = "same.png", 120, 80
	in := spec.NoteSaveInput{BaseVersion: 1, Body: "two pictures", Files: []media.FileRef{one, two}}
	saves := func(what string, in spec.NoteSaveInput, version int) {
		t.Helper()
		code, out, e := w.save(t, note, w.maiToken, in)
		if code != 200 || out.Version != version {
			t.Fatalf("%s: %d %+v %+v", what, code, out, e)
		}
	}
	saves("the save", in, 2)
	saves("the same again", in, 2)
	got := w.text(t, note, w.maiToken)
	if len(got.Files) != 2 || got.Files[1].Width != 120 || got.Files[0].Width != 0 {
		t.Errorf("stored %+v", got.Files)
	}
	saves("what was read back", spec.NoteSaveInput{BaseVersion: 2, Body: got.Body, Files: got.Files}, 2)
	// A third use beside them says another size: the note's own counts, and the
	// same save again is still the same version.
	three := one
	three.Name, three.Width, three.Height = "third.png", 7, 7
	in = spec.NoteSaveInput{BaseVersion: 2, Body: "three", Files: []media.FileRef{two, three}}
	saves("a third use", in, 3)
	saves("the third use again", in, 3)
	if got := w.text(t, note, w.maiToken).Files; got[0] != two || got[1].Width == 7 || got[1].Name != "third.png" {
		t.Errorf("the third use is stored as %+v", got)
	}
}
