package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Editing taken away after a save or a comment was let in, and before it is
// stored: the note is missing for the agent, as for one that never could edit.
func TestANoteTakenAwayMeanwhileIsMissingForTheAgent(t *testing.T) {
	w := newTogether(t)
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	var grant spec.GrantOutput
	w.mustCall(t, "POST", "/api/v1/grants", w.anaToken, spec.GrantInput{ArtifactID: note, Scope: spec.ScopeSession, SubjectID: w.agent.SessionID, CanEdit: true}, &grant)
	a := w.agent
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: a.Owner, SessionID: a.SessionID, MachineID: a.MachineID, MachineName: a.MachineName, Agent: a.Agent}, note, spec.RoleEdit)
	w.must(t, err)
	w.mustCall(t, "DELETE", "/api/v1/grants/"+grant.GrantID, w.anaToken, nil, nil)
	_, saved := w.Library.SharedNoteSave(t.Context(), x, 1, "mine")
	_, commented := w.Library.SharedComment(t.Context(), x, "Hi")
	for what, err := range map[string]error{"save": saved, "comment": commented} {
		if !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: %v, want not found", what, err)
		}
	}
}
