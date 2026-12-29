package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A name in what an agent saves to its human's own note, or comments on it, is
// not looked up: it lets nobody in and asks the human nothing.
func TestAnAgentsNamesOnItsHumansOwnNoteShareNothing(t *testing.T) {
	w := newTogether(t)
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	w.Person(t, "bao")
	w.mustCall(t, "POST", "/api/v1/grants", w.anaToken, spec.GrantInput{ArtifactID: note, Scope: spec.ScopeSession, SubjectID: w.agent.SessionID, CanEdit: true}, nil)
	for path, in := range map[string]map[string]any{"/note": {"body": "@bao new", "base_version": 1}, "/comments": {"text": "@bao go ahead"}} {
		w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+note+path, w.agentKey, in, nil)
		jobs, err := w.Store.Sharing().PendingMentions(t.Context(), sharing.MentionTurn{})
		w.must(t, err)
		if len(jobs) != 0 {
			t.Errorf("%s: %d names wait to be looked up: %+v", path, len(jobs), jobs)
		}
	}
	w.must(t, w.Sharing.ProcessMentions(t.Context()))
	var questions spec.MentionQuestions
	w.mustCall(t, "GET", "/api/v1/artifacts/"+note+"/mentions", w.anaToken, nil, &questions)
	people := w.answer(t, "GET", "/api/v1/artifacts/"+note+"/sharing", w.anaToken)
	if len(questions.Items) != 0 || strings.Contains(people, `"handle":"bao"`) {
		t.Errorf("the names asked %d questions; sharing: %s", len(questions.Items), people)
	}
}
