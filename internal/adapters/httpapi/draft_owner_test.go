package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A discard in another account must not make an older app's own edit
// look like a concurrent change, even if the drafts have the same id.
func TestDiscardLeavesAnotherAccountsLastSave(t *testing.T) {
	h := newHarness(t)
	_, a := h.Public(t)
	_, b := h.Person(t, "bao")
	const drafts = "/api/v1/drafts"
	var first, next spec.DraftOutput
	h.mustCall(t, "POST", drafts, a, spec.DraftInput{Title: "Plan", Body: "first"}, &first)
	var zero int64
	h.mustCall(t, "POST", drafts, b, spec.DraftInput{NewID: first.ID, Revision: &zero, Title: "Other", Body: "other"}, nil)
	h.mustCall(t, "DELETE", drafts+"/"+first.ID, b, nil, nil)
	h.mustCall(t, "POST", drafts, a, spec.DraftInput{ID: first.ID, Title: "Plan", Body: "second"}, &next)
	if next.OtherDraft != "" {
		t.Fatal("editing my own text created a separate draft after another account discarded theirs")
	}
}

func TestTwoAccountsCanPublishTheirOwnUnversionedSave(t *testing.T) {
	h := newHarness(t)
	_, a := h.Public(t)
	_, b := h.Person(t, "bao")
	id := kernel.NewID("d")
	const drafts = "/api/v1/drafts"
	for _, token := range []string{a, b} {
		h.mustCall(t, "POST", drafts, token, spec.DraftInput{NewID: id, Title: "Plan", Body: "text"}, nil)
	}
	for i, token := range []string{a, b} {
		if code, e := h.call(t, "POST", drafts+"/"+id+"/publish", token, nil, nil); code != http.StatusCreated {
			t.Errorf("account %d publishing its own save: %d %+v", i, code, e)
		}
	}
}
