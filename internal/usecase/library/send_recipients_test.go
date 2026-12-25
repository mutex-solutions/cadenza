package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Answers and comments sent together follow the same rule as one sent
// alone, item by item: each goes to the agent session that asked or made
// that version.

// twoAskers is an artifact with a question of its maker and one of an agent
// the owner let edit, which also added version 2.
func twoAskers(t *testing.T) (f *together, makers, editors, editorsPost string) {
	t.Helper()
	f = setupTogether(t)
	f.allowEdit(t, f.ed)
	v2, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	mine, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Ship on Friday?", RetryID: "q-maker"})
	mustOK(t, err)
	theirs, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Blue or green?", RetryID: "q-editor"})
	mustOK(t, err)
	return f, mine.QuestionID, theirs.QuestionID, v2.PostID
}

func inboxTexts(t *testing.T, f *together, a library.Actor) string {
	t.Helper()
	resp, err := f.Library.Responses(ctx, a)
	mustOK(t, err)
	var words []string
	for _, it := range resp.Items {
		words = append(words, it.Text)
	}
	return strings.Join(words, "|")
}

func TestASendReachesEachAsker(t *testing.T) {
	f, mine, theirs, v2 := twoAskers(t)
	out, err := f.Library.SendAnswers(ctx, f.owner, f.art, library.SendAnswersInput{SendID: "send-0001",
		Answers:  []library.QueuedAnswer{{QuestionID: theirs, Text: "use blue"}, {QuestionID: mine, Text: "ship on Monday"}},
		Comments: []library.QueuedComment{{PostID: v2, Kind: librarydomain.ReplyNote, Text: "too long"}}})
	mustOK(t, err)
	if got := inboxTexts(t, f, f.ed); got != "too long|use blue" {
		t.Errorf("the editor's inbox: %q, want its comment and its answer", got)
	}
	if got := inboxTexts(t, f, f.a); got != "ship on Monday" {
		t.Errorf("the maker's inbox: %q, want only its answer", got)
	}
	want := []string{f.ed.SessionID, f.ed.SessionID, f.a.SessionID}
	for i, r := range out.Replies {
		if r.To == nil || r.To.SessionID != want[i] {
			t.Errorf("the receipt names %+v for reply %d, want %s", r.To, i+1, want[i])
		}
	}
	again, err := f.Library.SendAnswers(ctx, f.owner, f.art, library.SendAnswersInput{SendID: "send-0001",
		Answers:  []library.QueuedAnswer{{QuestionID: theirs, Text: "use blue"}, {QuestionID: mine, Text: "ship on Monday"}},
		Comments: []library.QueuedComment{{PostID: v2, Kind: librarydomain.ReplyNote, Text: "too long"}}})
	if err != nil || !again.Replayed || again.Replies[0].To == nil || again.Replies[0].To.SessionID != f.ed.SessionID {
		t.Errorf("the same send again: %+v %v", again, err)
	}
}

// One item whose agent can't edit any more refuses the whole send, by name;
// the owner then names an agent for that item.
func TestASendForARemovedAgentIsRefusedWhole(t *testing.T) {
	f, mine, theirs, _ := twoAskers(t)
	grants, err := f.Permission.Grants(ctx, f.owner)
	mustOK(t, err)
	for _, g := range grants.Grants {
		mustOK(t, f.Permission.SetGrantEdit(ctx, f.owner, g.ID, permission.GrantEditInput{}))
	}
	send := library.SendAnswersInput{SendID: "send-0002",
		Answers: []library.QueuedAnswer{{QuestionID: mine, Text: "ship on Monday"}, {QuestionID: theirs, Text: "use blue"}}}
	_, err = f.Library.SendAnswers(ctx, f.owner, f.art, send)
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), theirs) || !strings.Contains(err.Error(), "nothing was sent") {
		t.Fatalf("a send with an answer for an agent that can't edit any more: %v", err)
	}
	if got := inboxTexts(t, f, f.a); got != "" {
		t.Fatalf("a part of the refused send was stored: %q", got)
	}
	send.Answers[1].SessionID = f.a.SessionID
	out, err := f.Library.SendAnswers(ctx, f.owner, f.art, send)
	mustOK(t, err)
	if got := inboxTexts(t, f, f.a); got != "ship on Monday|use blue" {
		t.Errorf("the agent the owner chose got %q", got)
	}
	if to := out.Replies[1].To; to == nil || to.SessionID != f.a.SessionID {
		t.Errorf("the receipt names %+v", to)
	}
	if got := inboxTexts(t, f, f.ed); got != "" {
		t.Errorf("the agent that can't edit any more got %q", got)
	}
}

// An agent the owner took editing away from doesn't read what it hasn't
// picked up, and acknowledging its inbox doesn't mark that as picked up.
func TestALoweredAgentPicksUpNothingOfThatArtifact(t *testing.T) {
	f, _, theirs, _ := twoAskers(t)
	_, err := f.Library.Answer(ctx, f.owner, theirs, library.AnswerInput{Text: "the launch code is blue"})
	mustOK(t, err)
	own, err := f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes", RetryID: "own", Attachments: note("mine")})
	mustOK(t, err)
	grants, err := f.Permission.Grants(ctx, f.owner)
	mustOK(t, err)
	for _, g := range grants.Grants {
		mustOK(t, f.Permission.SetGrantEdit(ctx, f.owner, g.ID, permission.GrantEditInput{}))
	}
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: own.PostID, Kind: librarydomain.ReplyNote, Text: "nice notes"})
	mustOK(t, err)
	if got := inboxTexts(t, f, f.ed); got != "nice notes" {
		t.Fatalf("the inbox of the agent that can't edit any more: %q", got)
	}
	f.pickUp(t, f.ed)
	if _, _, err := f.Library.QuestionState(ctx, f.ed, theirs); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("waiting on its question: %v, want forbidden", err)
	}
	for _, r := range f.replies(t) {
		if r.Text == "the launch code is blue" && r.Delivered {
			t.Errorf("the answer it never read counts as picked up")
		}
	}
}
