package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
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

func TestOwnNoteCommentNamesTheAgent(t *testing.T) {
	w := newTogether(t)
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	machine, err := w.Access.Authenticate(t.Context(), w.machine)
	w.must(t, err)
	a, err := w.Access.MintSessionKey(t.Context(), machine, access.SessionKeyInput{Agent: "mai", AgentSessionID: "editor"})
	w.must(t, err)
	w.mustCall(t, "POST", "/api/v1/grants", w.anaToken, spec.GrantInput{ArtifactID: note, Scope: spec.ScopeSession, SubjectID: a.SessionID, CanEdit: true}, nil)
	w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+note+"/comments", a.SessionKey, spec.SharedCommentInput{Text: "Friday @bao"}, nil)
	w.edits(t, work{page: note})
	for _, token := range []string{w.anaToken, w.maiToken} {
		code, v, _ := w.view(t, note, token, spec.ShowsAuthors)
		if code != 200 || len(v.Replies) != 1 || v.Replies[0].Text != "Friday @bao" {
			t.Fatalf("comment: %d %+v", code, v.Replies)
		}
		by := v.Replies[0].Author
		if by == nil || by.You || by.Name != "mai, agent of @ana" || by.Handle != "ana" || !by.Agent {
			t.Errorf("author: %+v", by)
		}
	}
	if code, v, _ := w.view(t, note, w.anaToken, ""); code != 200 || len(v.Replies) != 1 || v.Replies[0].Text != "mai, agent commented: Friday @bao" {
		t.Errorf("without authors: %d %+v", code, v.Replies)
	} else if m := v.Replies[0].Mentions; len(m) != 1 || m[0].Start != len("mai, agent commented: Friday ") {
		t.Errorf("mentions without authors: %+v", m)
	}
}
