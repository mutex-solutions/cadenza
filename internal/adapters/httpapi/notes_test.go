package httpapi_test

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// noteApp is an app without Publish and the canvas it writes.
type noteApp struct {
	h     *harness
	owner string
	d     spec.DraftOutput
	rev   int64
}

func (a *noteApp) save(t *testing.T, body string) {
	t.Helper()
	in := spec.DraftInput{ID: a.d.ID, Title: "Trip", Body: body, Revision: &a.rev, Live: true}
	a.h.mustCall(t, "POST", "/api/v1/drafts", a.owner, in, &a.d)
	a.rev = a.d.Revision
}

func (a *noteApp) keep(t *testing.T, query string) (int, spec.PublishOutput) {
	t.Helper()
	var out spec.PublishOutput
	code, _ := a.h.call(t, "POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%d%s", a.d.ID, a.rev, query), a.owner, nil, &out)
	return code, out
}

func (a *noteApp) view(t *testing.T) spec.ThreadView {
	t.Helper()
	var v spec.ThreadView
	a.h.mustCall(t, "GET", "/api/v1/threads/"+a.d.ArtifactID, a.owner, nil, &v)
	return v
}

// same fails unless got is want.
func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

// A canvas that saves itself, over HTTP: the app learns from the version
// that the server keeps versions, saves with live and asks to keep with
// keep=true.
func TestANoteSavesItselfOverHTTP(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	var v spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	same(t, "the version names notes", slices.Contains(v.Features, spec.FeatureNotes), true)
	a := &noteApp{h: h, owner: owner}
	a.save(t, "Pack the")
	code, _ := a.keep(t, "&keep=yes")
	same(t, "keep=yes", code, http.StatusBadRequest)
	code, _ = a.keep(t, "&keep=")
	same(t, "keep without a value", code, http.StatusBadRequest)
	code, first := a.keep(t, "&keep=true")
	same(t, "keep now", []any{code, first.Version, first.ArtifactID != ""}, []any{http.StatusCreated, 1, true})
	a.save(t, "Pack the tent")
	same(t, "the save names the note and its version", []any{a.d.ArtifactID, a.d.BaseVersion}, []any{first.ArtifactID, 1})
	view := a.view(t)
	same(t, "the thread names its draft and that text waits",
		[]any{view.Draft.ID, view.Draft.Live, view.Draft.Dirty, view.Draft.Revision, len(view.Posts)}, []any{a.d.ID, true, true, a.rev, 1})
	var draft spec.Draft
	h.mustCall(t, "GET", "/api/v1/drafts/"+a.d.ID, owner, nil, &draft)
	same(t, "the draft", []any{draft.Live, draft.Dirty, draft.Body}, []any{true, true, "Pack the tent"})

	// A save from before the latest one is refused and names the note.
	stale := a.rev - 1
	in := spec.DraftInput{ID: a.d.ID, Title: "Trip", Body: "late", Revision: &stale, Live: true}
	code, e := h.call(t, "POST", "/api/v1/drafts", owner, in, nil)
	same(t, "a late save", []any{code, e.ArtifactID}, []any{http.StatusConflict, first.ArtifactID})
	// Without keep the draft goes, as an app before notes expects.
	a.save(t, "Pack the tent and the stove")
	code, last := a.keep(t, "")
	same(t, "publish without keep", []any{code, last.Version}, []any{http.StatusCreated, 3})
	code, _ = h.call(t, "GET", "/api/v1/drafts/"+a.d.ID, owner, nil, nil)
	same(t, "the draft after a publish without keep", code, http.StatusNotFound)
}

// The answer to a discard names the canvas that stays, and says so when none
// does: an app takes a missing field for an older server's.
func TestADiscardSaysWhichCanvasStays(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	for _, kept := range []bool{false, true} {
		a := &noteApp{h: h, owner: owner}
		a.save(t, "Pack the tent")
		if kept {
			a.keep(t, "&keep=true")
			h.mustCall(t, "GET", "/api/v1/drafts/"+a.d.ID, owner, nil, &a.d)
		}
		var out spec.DiscardDraftOutput
		h.mustCall(t, "DELETE", fmt.Sprintf("/api/v1/drafts/%s?revision=%d", a.d.ID, a.rev), owner, nil, &out)
		if out.ArtifactID == nil || *out.ArtifactID != a.d.ArtifactID || (*out.ArtifactID != "") != kept {
			t.Fatalf("kept %v: the discard says %v, want %q", kept, out.ArtifactID, a.d.ArtifactID)
		}
	}
}

// An agent reads what is written as a version, and nothing waits after.
func TestAnAgentReadsANoteOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	h.mustCall(t, "POST", "/api/v1/access/level", owner, spec.AccessLevelInput{Level: spec.LevelEverything}, nil)
	a := &noteApp{h: h, owner: owner}
	a.save(t, "Pack the")
	a.keep(t, "&keep=true")
	a.save(t, "Pack the tent")
	var read spec.ArtifactContent
	h.mustCall(t, "GET", "/api/v1/artifacts/"+a.d.ArtifactID, agent, nil, &read)
	same(t, "the agent reads what is written, as version 2", []any{read.Version, len(read.Posts), read.Posts[0].Summary},
		[]any{2, 1, "Pack the tent"})
	view := a.view(t)
	same(t, "after the agent read, nothing waits", []any{view.Draft.Dirty, view.Draft.BaseVersion, len(view.Posts)}, []any{false, 2, 2})
	var list spec.DraftList
	h.mustCall(t, "GET", "/api/v1/drafts", owner, nil, &list)
	same(t, "a note at rest is no draft in the list", len(list.Drafts), 0)
}
