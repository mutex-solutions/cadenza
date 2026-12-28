package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// anasPhone is the title and body of everything Ana's phone gets for what do does.
func (w *team) anasPhone(t *testing.T, private bool, do func(x library.Reach)) []string {
	t.Helper()
	set := notifydomain.DefaultPreferences()
	set.Shows, set.PrivateTitles = hiding(private), private
	_, err := w.Notify.SaveSettings(ctx, w.ana, set)
	noErr(t, err)
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.mai}, w.plan, librarydomain.RoleEdit)
	noErr(t, err)
	had := len(w.Push.Messages())
	do(x)
	drain(t, w.Env, sub)
	var got []string
	for _, m := range w.Push.Messages()[had:] {
		got = append(got, m.Title+": "+m.Body)
		if m.Kind != notifydomain.KindShared || m.URL != "/a/"+w.plan || private && strings.Contains(m.Title+m.Body, "Plan") {
			t.Errorf("%+v", m)
		}
	}
	return got
}

// writesInANote is Mai writing in a note of Ana's for 40 minutes.
func writesInANote(t *testing.T, w *team) func(library.Reach) {
	t.Helper()
	d, err := w.Library.SaveDraft(ctx, w.ana, library.DraftInput{Title: "Plan", Body: "one"})
	noErr(t, err)
	out, err := w.Library.PublishDraft(ctx, w.ana, library.PublishDraftInput{ID: d.ID})
	noErr(t, err)
	w.plan = out.ArtifactID
	w.place(t, librarydomain.RoleEdit, librarydomain.ShareIn, w.Clock.Now())
	return func(library.Reach) {
		x, err := w.Library.Resolve(ctx, library.Caller{Account: w.mai}, w.plan, librarydomain.RoleEdit)
		noErr(t, err)
		sub := w.Bus.SubscribeTo(w.ana, 100)
		defer sub.Close()
		for v := range 20 { // each is heard before the next
			_, err := w.Library.SaveNote(ctx, x, library.NoteSave{BaseVersion: v + 1, Body: kernel.NewID("x")})
			noErr(t, err)
			w.Clock.Advance(2*time.Minute + time.Second)
			drain(t, w.Env, sub)
		}
	}
}

// Ana hears once of what Mai does in her artifact, by Mai's name and what she
// did, and of nothing she did herself.
func TestTheOwnerHearsWhatAnInvitedPersonDid(t *testing.T) {
	ask := func(t *testing.T, w *team, review bool) string {
		out, err := w.Library.Ask(ctx, w.agent, library.AskInput{ThreadID: w.plan, Text: "Ship it?", Why: "x", IfYes: "y", IfNo: "z", RetryID: kernel.NewID("q"), Review: review})
		noErr(t, err)
		return out.QuestionID
	}
	latest := func(t *testing.T, w *team) string {
		posts, err := w.Store.Library().ListPosts(ctx, w.ana, w.plan)
		noErr(t, err)
		return posts[len(posts)-1].ID
	}
	for name, c := range map[string]struct {
		do            func(t *testing.T, w *team) func(x library.Reach)
		want, private string
	}{
		"answers": {func(t *testing.T, w *team) func(library.Reach) {
			q := ask(t, w, false)
			return func(x library.Reach) {
				_, err := w.Library.AnswerAs(ctx, x, q, library.AnswerInput{Text: "yes"})
				noErr(t, err)
			}
		}, "mai answered a question in something you shared: Plan", "Someone answered a question in something you shared: Open Cadenza to see it."},
		"approves in a send, once": {func(t *testing.T, w *team) func(library.Reach) {
			q, r := ask(t, w, false), ask(t, w, true)
			return func(x library.Reach) {
				_, err := w.Library.SendAnswersAs(ctx, x, library.SendAnswersInput{SendID: "send-0001", Answers: []library.QueuedAnswer{{QuestionID: q, Skip: true}},
					Comments: []library.QueuedComment{{PostID: latest(t, w), Kind: librarydomain.ReplyNote, Text: "good"}}, Review: &library.QueuedReview{QuestionID: r, PostID: latest(t, w), Verdict: librarydomain.VerdictApprove}})
				noErr(t, err)
			}
		}, "mai approved something you shared: Plan", "Someone approved something you shared: Open Cadenza to see it."},
		"comments twice, one after the other": {func(t *testing.T, w *team) func(library.Reach) {
			return func(x library.Reach) {
				for range 2 {
					_, err := w.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: latest(t, w), Kind: librarydomain.ReplyNote, Text: "hm"})
					noErr(t, err)
				}
			}
		}, "mai commented on something you shared: Plan", "Someone commented on something you shared: Open Cadenza to see it."},
		"puts a version back": {func(t *testing.T, w *team) func(library.Reach) {
			w.post(t, w.plan, "Plan")
			w.Clock.Advance(time.Hour)
			return func(x library.Reach) {
				_, err := w.Library.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 2})
				noErr(t, err)
			}
		}, "mai restored an earlier version of something you shared: Plan", "Someone restored an earlier version of something you shared: Open Cadenza to see it."},
		"writes in a note that saves itself": {writesInANote,
			"mai wrote in something you shared: Plan", "Someone wrote in something you shared: Open Cadenza to see it."},
		"the owner's own": {func(t *testing.T, w *team) func(library.Reach) {
			q := ask(t, w, false)
			return func(library.Reach) {
				_, err := w.Library.Answer(ctx, w.ana, q, library.AnswerInput{Text: "yes"})
				noErr(t, err)
				_, err = w.Library.PutBack(ctx, w.ana, w.plan, library.PutBackInput{Version: 1, BaseVersion: 1})
				if err == nil {
					t.Error("the latest version is put back")
				}
			}
		}, "", ""},
	} {
		for _, private := range []bool{false, true} {
			w := setupTeam(t, librarydomain.RoleEdit)
			w.phone(t, w.ana, "ana")
			want := c.want
			if private {
				want = c.private
			}
			if got := strings.Join(w.anasPhone(t, private, c.do(t, w)), " | "); got != want {
				t.Errorf("%s, private %v: %q, want %q", name, private, got, want)
			}
		}
	}
}

func TestTheOwnerHearsWhoseAgentCommented(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	w.phone(t, w.ana, "ana")
	start, err := w.Access.PairStart(ctx, "home", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	noErr(t, err)
	_, err = w.Access.PairApprove(ctx, w.mai, start.Code, "home")
	noErr(t, err)
	poll, err := w.Access.PairPoll(ctx, start.PairID, start.Secret)
	noErr(t, err)
	_, a := w.Session(t, poll.MachineKey, "writer")
	_, err = w.Permission.SetLevel(ctx, w.mai, 4)
	noErr(t, err)
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.mai, SessionID: a.SessionID}, w.plan, librarydomain.RoleEdit)
	noErr(t, err)
	got := w.anasPhone(t, false, func(library.Reach) { _, err := w.Library.SharedComment(ctx, x, "hi"); noErr(t, err) })
	if len(got) != 1 || got[0] != "Claude Code, agent of @mai commented on something you shared: Plan" {
		t.Fatal(got)
	}
}
