package library_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

func askedAndAnswered(t *testing.T, f *fixture) library.AskOutput {
	t.Helper()
	asked, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Ship on Monday?", Why: "The release is ready", IfYes: "I ship", IfNo: "I wait", RetryID: "ask-1"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, asked.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	return asked
}

// The next session of the same agent has an empty inbox, yet something waits
// for the session before it: the inbox says where, at once, also while that
// session may still work. It promises nothing and offers no take-over.
func TestEmptyInboxNamesWhatAnotherSessionLeftUnread(t *testing.T) {
	f := setup(t)
	asked := askedAndAnswered(t, f)
	_, next := f.Session(t, f.mk, "session-2")
	for _, wait := range []time.Duration{0, 10 * time.Minute} {
		f.Clock.Advance(wait)
		resp, err := f.Library.Responses(ctx, next)
		mustOK(t, err)
		for _, want := range []string{asked.ThreadID, `"Ship on Monday?"`, "goes only to that session", "carry on", "in a new artifact: `cadenza ask \"…\" --why \"…\" --if-yes \"…\" --if-no \"…\"`"} {
			if !strings.Contains(resp.NextStep, want) {
				t.Fatalf("after %v next step lacks %q: %q", wait, want, resp.NextStep)
			}
		}
		for _, not := range []string{"--artifact", "comes to this inbox", "post or ask there"} {
			if strings.Contains(resp.NextStep, not) {
				t.Fatalf("after %v next step says %q: %q", wait, not, resp.NextStep)
			}
		}
		if len(resp.Items) != 0 {
			t.Fatalf("the answer is not this session's: %+v", resp.Items)
		}
	}
}

// A correction stays with the session that got the first answer: the inbox
// must not promise that a post there brings it.
func TestLeftUnreadCorrectionIsNotPromised(t *testing.T) {
	f := setup(t)
	asked := askedAndAnswered(t, f)
	resp, err := f.Library.Responses(ctx, f.a)
	mustOK(t, err)
	mustOK(t, f.Library.Ack(ctx, f.a, resp.Cursor))
	_, err = f.Library.Answer(ctx, f.owner, asked.QuestionID, library.AnswerInput{Text: "no, wait", Again: true})
	mustOK(t, err)
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(10 * time.Minute)
	resp, err = f.Library.Responses(ctx, next)
	mustOK(t, err)
	if !strings.Contains(resp.NextStep, asked.ThreadID) || strings.Contains(resp.NextStep, "comes to this inbox") {
		t.Fatalf("next step: %q", resp.NextStep)
	}
}

// A remark answers no question, so it is not called an answer.
func TestLeftUnreadRemarkIsNotCalledAnAnswer(t *testing.T) {
	f := setup(t)
	posted, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: posted.PostID, Kind: librarydomain.ReplyNote, Text: "Shorten part 2"})
	mustOK(t, err)
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(10 * time.Minute)
	resp, err := f.Library.Responses(ctx, next)
	mustOK(t, err)
	if !strings.Contains(resp.NextStep, posted.ThreadID) || strings.Contains(resp.NextStep, "answer") {
		t.Fatalf("a remark is called an answer: %q", resp.NextStep)
	}
}

// What another session left unread doesn't hide a new version of what this
// one read: the inbox says both, and not that nothing is new.
func TestLeftUnreadKeepsTheUpdates(t *testing.T) {
	f := setup(t)
	_, reader := f.Session(t, f.mk, "session-2")
	v := showRound(t, f, "", "r1", false)
	_, err := f.Library.ReadArtifact(ctx, reader, v.ThreadID, "")
	mustOK(t, err)
	mustOK(t, f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: v.ThreadID, Version: 1}}}))
	f.postVersions(t, v.ThreadID, "r2")
	asked := askedAndAnswered(t, f)
	f.Clock.Advance(10 * time.Minute)
	resp, err := f.Library.Responses(ctx, reader)
	mustOK(t, err)
	if len(resp.Updates) != 1 || !strings.Contains(resp.NextStep, `"Round r1": version 2`) || !strings.Contains(resp.NextStep, asked.ThreadID) {
		t.Fatalf("updates %+v, next step %q", resp.Updates, resp.NextStep)
	}
}

// sessionAt is a session of the same agent on f's computer that works in cwd
// and repo.
func sessionAt(t *testing.T, f *fixture, id, cwd, repo string) library.Actor {
	t.Helper()
	m, err := f.Access.Authenticate(ctx, f.mk)
	mustOK(t, err)
	out, err := f.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: id, Cwd: cwd, Repo: repo})
	mustOK(t, err)
	p, err := f.Access.Authenticate(ctx, out.SessionKey)
	mustOK(t, err)
	return library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}
}

// A chat in another project is not told of work that isn't its own; one in
// the same repository, another folder of it, is.
func TestLeftUnreadIsOnlyForTheSameFolderOrRepository(t *testing.T) {
	f := setup(t)
	session := func(id, cwd, repo string) library.Actor { return sessionAt(t, f, id, cwd, repo) }
	f.a = session("shop-1", "/w/shop", "git@example.test:acme/shop")
	asked := askedAndAnswered(t, f)
	for name, c := range map[string]struct {
		cwd, repo string
		told      bool
	}{
		"same folder":             {"/w/shop", "", true},
		"same repository":         {"/w/shop/api", "git@example.test:acme/shop", true},
		"another project":         {"/w/blog", "git@example.test:acme/blog", false},
		"another folder, no repo": {"/w/notes", "", false},
		"doesn't say (as by MCP)": {"", "", true},
	} {
		resp, err := f.Library.Responses(ctx, session(name, c.cwd, c.repo))
		mustOK(t, err)
		if strings.Contains(resp.NextStep, asked.ThreadID) != c.told {
			t.Errorf("%s: told %v, want %v: %q", name, !c.told, c.told, resp.NextStep)
		}
	}
}

// The session that asked hears nothing about itself, and one whose answer
// was read leaves nothing to tell.
func TestEmptyInboxSaysNothingWhenNoAnswerIsLeft(t *testing.T) {
	f := setup(t)
	asked := askedAndAnswered(t, f)
	resp, err := f.Library.Responses(ctx, f.a)
	mustOK(t, err)
	if len(resp.Items) != 1 || strings.Contains(resp.NextStep, "earlier session") {
		t.Fatalf("own inbox: %q %+v", resp.NextStep, resp.Items)
	}
	mustOK(t, f.Library.Ack(ctx, f.a, resp.Cursor))
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(10 * time.Minute)
	resp, err = f.Library.Responses(ctx, next)
	mustOK(t, err)
	if resp.NextStep != "Nothing new from the owner. Carry on." {
		t.Fatalf("a read answer of %s must not be named: %q", asked.ThreadID, resp.NextStep)
	}
}

// Hidden work looks like it doesn't exist: it is not named either.
func TestLeftUnreadFollowsWhatTheSessionMaySee(t *testing.T) {
	f := setup(t)
	asked := askedAndAnswered(t, f)
	_, next := f.Session(t, f.mk, "session-2")
	resp, err := f.Library.Responses(ctx, next)
	mustOK(t, err)
	if !strings.Contains(resp.NextStep, asked.ThreadID) {
		t.Fatalf("not named before it is hidden: %q", resp.NextStep)
	}
	mustOK(t, f.Permission.SetArtifactAccess(ctx, f.owner, asked.ThreadID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleFollow, Hidden: true}))
	resp, err = f.Library.Responses(ctx, next)
	mustOK(t, err)
	if strings.Contains(resp.NextStep, asked.ThreadID) || strings.Contains(resp.NextStep, "Ship on Monday") {
		t.Fatalf("hidden work was named: %q", resp.NextStep)
	}
}

// Once a later session asked its human again, no session hears the note any
// more. A question from before the answer, or one taken back, is not that; what
// the owner sends to the ended session afterwards is told again.
func TestLeftUnreadEndsWhenALaterSessionAskedAgain(t *testing.T) {
	f := setup(t)
	f.Clock.Advance(time.Minute)
	_, next := f.Session(t, f.mk, "session-2")
	ask := func(id string) library.AskOutput {
		t.Helper()
		f.Clock.Advance(time.Minute)
		out, err := f.Library.Ask(ctx, next, library.AskInput{Text: "Still Monday? " + id, Why: "My earlier session ended", IfYes: "I ship", IfNo: "I wait", RetryID: id})
		mustOK(t, err)
		f.Clock.Advance(time.Minute)
		return out
	}
	told := func(when string, a library.Actor, thread string, want bool) {
		t.Helper()
		resp, err := f.Library.Responses(ctx, a)
		mustOK(t, err)
		if strings.Contains(resp.NextStep, thread) != want {
			t.Fatalf("%s: told %v, want %v: %q", when, !want, want, resp.NextStep)
		}
	}
	ask("before the answer")
	asked := askedAndAnswered(t, f)
	told("asked before the answer", next, asked.ThreadID, true)
	taken := ask("taken back")
	_, err := f.Library.Withdraw(ctx, next, library.WithdrawInput{IDs: []string{taken.QuestionID}})
	mustOK(t, err)
	told("the question was taken back", next, asked.ThreadID, true)
	ask("again")
	told("asked again", next, asked.ThreadID, false)
	_, third := f.Session(t, f.mk, "session-3")
	told("a third session", third, asked.ThreadID, false)
	v, err := f.Library.ThreadView(ctx, f.owner, asked.ThreadID)
	mustOK(t, err)
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: v.Posts[0].ID, Kind: librarydomain.ReplyNote, Text: "Tuesday is fine too"})
	mustOK(t, err)
	told("the owner wrote again", third, asked.ThreadID, true)
}

// A session that was there before the one that ended works on something else:
// its questions don't end the note.
func TestLeftUnreadStaysWhenAnEarlierSessionAsks(t *testing.T) {
	f := setup(t)
	earlier := f.a
	f.Clock.Advance(time.Minute)
	_, f.a = f.Session(t, f.mk, "session-2")
	asked := askedAndAnswered(t, f)
	f.Clock.Advance(time.Minute)
	_, err := f.Library.Ask(ctx, earlier, library.AskInput{Text: "Blue?", Why: "The logo", IfYes: "blue", IfNo: "red", RetryID: "other"})
	mustOK(t, err)
	_, next := f.Session(t, f.mk, "session-3")
	resp, err := f.Library.Responses(ctx, next)
	mustOK(t, err)
	if !strings.Contains(resp.NextStep, asked.ThreadID) {
		t.Fatalf("not named: %q", resp.NextStep)
	}
}

// Another agent's sessions on the computer are not "another session of yours".
func TestLeftUnreadIsOnlyForTheSameAgent(t *testing.T) {
	f := setup(t)
	asked := askedAndAnswered(t, f)
	codex := otherAgent(t, f)
	f.Clock.Advance(10 * time.Minute)
	resp, err := f.Library.Responses(ctx, codex)
	mustOK(t, err)
	if strings.Contains(resp.NextStep, asked.ThreadID) {
		t.Fatalf("another agent heard of it: %q", resp.NextStep)
	}
}

// Waiting on a question another session asked says why it can't, and what
// to do: never a post there to take the work over, nor the fix of a post
// ("start a new artifact"), which brings no answer.
func TestWaitOnAnotherSessionsQuestionSaysWhatToDo(t *testing.T) {
	f := setup(t)
	asked, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Ship on Monday?", Why: "The release is ready", IfYes: "I ship", IfNo: "I wait", RetryID: "ask-1"})
	mustOK(t, err)
	_, next := f.Session(t, f.mk, "session-2")
	codex := otherAgent(t, f)
	refused := func(when string, a library.Actor) {
		t.Helper()
		_, _, err := f.Library.QuestionState(ctx, a, asked.QuestionID)
		fix := fixOf(err)
		if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "only that session gets its answer") ||
			!strings.Contains(fix, "`cadenza ask`") || !strings.Contains(fix, "cadenza open "+asked.ThreadID) ||
			strings.Contains(fix, "moves it") || strings.Contains(fix, "new artifact") {
			t.Fatalf("%s: %v (fix %q)", when, err, fix)
		}
	}
	refused("same agent, a moment later", next)
	refused("another agent", codex)
	f.Clock.Advance(10 * time.Minute)
	refused("same agent, once the asker is idle", next)
	// A post there keeps the fix that fits a post.
	_, err = f.Library.Show(ctx, codex, library.ShowInput{Title: "v2", ThreadID: asked.ThreadID, RetryID: "r9",
		Attachments: []library.AttachmentInput{f.uiChangeBy(t, codex)}})
	if !kernel.Is(err, kernel.KindForbidden) || strings.Contains(fixOf(err), "cadenza ask") {
		t.Fatalf("post to another agent's artifact: %v (fix %q)", err, fixOf(err))
	}
}

// otherAgent is a session of another agent on the same computer.
func otherAgent(t *testing.T, f *fixture) library.Actor {
	t.Helper()
	m, err := f.Access.Authenticate(ctx, f.mk)
	mustOK(t, err)
	out, err := f.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "codex", AgentSessionID: "thread-1"})
	mustOK(t, err)
	p, err := f.Access.Authenticate(ctx, out.SessionKey)
	mustOK(t, err)
	return library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}
}

func fixOf(err error) string {
	var ke *kernel.Error
	if errors.As(err, &ke) {
		return ke.Fix
	}
	return ""
}

// A question with no choices is read as yes/no; the refusal says so and
// names both ways out.
func TestAskWithoutChoicesSaysItIsReadAsYesNo(t *testing.T) {
	f := setup(t)
	_, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "What port should the API listen on?", Why: "8080 is taken", RetryID: "ask-1"})
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.Kind != kernel.KindInvalid || !strings.Contains(ke.Msg, "without choices is read as yes/no") ||
		strings.Contains(ke.Fix, "write their own") || !strings.Contains(ke.Fix, "--choice") || !strings.Contains(ke.Fix, "--if-yes") {
		t.Fatalf("%v (fix %q)", err, fixOf(err))
	}
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "What port should the API listen on?", Why: "8080 is taken",
		Choices: []string{"8081", "9000"}, RetryID: "ask-2"}); err != nil {
		t.Fatalf("with choices, as the fix says: %v", err)
	}
}

// done without an id marks the session's latest artifact, and says which.
func TestDoneSaysWhichArtifactItMarked(t *testing.T) {
	f := setup(t)
	for i, title := range []string{"One", "Two"} {
		_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: title, NewThread: true, RetryID: "r" + string(rune('1'+i)),
			Attachments: []library.AttachmentInput{f.uiChange(t)}})
		mustOK(t, err)
		f.Clock.Advance(1)
	}
	out, err := f.Library.Done(ctx, f.a, "", "finished")
	mustOK(t, err)
	if !out.OK || out.Title != "Two" || !kernel.HasPrefix(out.ThreadID, "t") {
		t.Fatalf("done said %+v", out)
	}
}

// The same post again returns the first one. Once its review is answered it
// says so, so the agent is not told to wait for an answer it has.
func TestRepeatedPostSaysItsQuestionIsClosed(t *testing.T) {
	f := setup(t)
	in := library.ShowInput{Title: "Plan", RetryID: "r1", Review: true, Attachments: []library.AttachmentInput{f.uiChange(t)}}
	first, err := f.Library.Show(ctx, f.a, in)
	mustOK(t, err)
	again, err := f.Library.Show(ctx, f.a, in)
	mustOK(t, err)
	if again.QuestionID != first.QuestionID || again.QuestionStatus != "" {
		t.Fatalf("while open: %+v", again)
	}
	_, err = f.Library.Answer(ctx, f.owner, first.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictApprove, PostID: first.PostID})
	mustOK(t, err)
	again, err = f.Library.Show(ctx, f.a, in)
	mustOK(t, err)
	if again.PostID != first.PostID || again.QuestionID != first.QuestionID || again.QuestionStatus != librarydomain.QuestionAnswered {
		t.Fatalf("after the answer: %+v", again)
	}
}

// A later session that asked somewhere else did not go on from this work: a
// session that doesn't say where it works is still told of it.
func TestLeftUnreadStaysWhenTheLaterAskerWorksElsewhere(t *testing.T) {
	f := setup(t)
	session := func(id, cwd, repo string) library.Actor { return sessionAt(t, f, id, cwd, repo) }
	f.a = session("shop-1", "/w/shop", "git@example.test:acme/shop")
	asked := askedAndAnswered(t, f)
	f.Clock.Advance(time.Minute)
	other := session("blog", "/w/blog", "blog")
	_, err := f.Library.Ask(ctx, other, library.AskInput{Text: "Blog?", Why: "test", IfYes: "yes", IfNo: "no", RetryID: "again"})
	mustOK(t, err)
	resp, err := f.Library.Responses(ctx, session("mcp", "", ""))
	mustOK(t, err)
	if !strings.Contains(resp.NextStep, asked.ThreadID) {
		t.Fatalf("a question in another repository ended the note: %s", resp.NextStep)
	}
	f.Clock.Advance(time.Minute)
	_, err = f.Library.Ask(ctx, session("shop-2", "/w/shop", ""), library.AskInput{Text: "Shop?", Why: "test", IfYes: "yes", IfNo: "no", RetryID: "shop again"})
	mustOK(t, err)
	if resp, err = f.Library.Responses(ctx, session("mcp", "", "")); err != nil || strings.Contains(resp.NextStep, asked.ThreadID) {
		t.Fatalf("a later session asked again in the same folder, still told: %q %v", resp.NextStep, err)
	}
}

// The note comes back when the owner writes again, however many replies
// already wait in the artifact.
func TestLeftUnreadReturnsAfterManyUnreadReplies(t *testing.T) {
	f := setup(t)
	f.Clock.Advance(time.Minute)
	_, next := f.Session(t, f.mk, "session-2")
	told := func(when string, a library.Actor, thread string, want bool) {
		t.Helper()
		resp, err := f.Library.Responses(ctx, a)
		mustOK(t, err)
		if strings.Contains(resp.NextStep, thread) != want {
			t.Fatalf("%s: told %v, want %v: %q", when, !want, want, resp.NextStep)
		}
	}
	asked := askedAndAnswered(t, f)
	v, err := f.Library.ThreadView(ctx, f.owner, asked.ThreadID)
	mustOK(t, err)
	note := func(text string) {
		t.Helper()
		_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: v.Posts[0].ID, Kind: librarydomain.ReplyNote, Text: text})
		mustOK(t, err)
	}
	for range 199 {
		note("more")
	}
	f.Clock.Advance(time.Minute)
	_, err = f.Library.Ask(ctx, next, library.AskInput{Text: "Still Monday?", Why: "My earlier session ended", IfYes: "I ship", IfNo: "I wait", RetryID: "again"})
	mustOK(t, err)
	f.Clock.Advance(time.Minute)
	told("asked again", next, asked.ThreadID, false)
	_, third := f.Session(t, f.mk, "session-3")
	told("a third session", third, asked.ThreadID, false)
	note("Tuesday is fine too")
	told("the owner wrote again", third, asked.ThreadID, true)
}

// An answer for a session that was let edit somebody else's artifact is
// named too, when that session ended before it read it.
func TestLeftUnreadNamesWhatWaitsForAnEditor(t *testing.T) {
	f := setupTogether(t)
	_, f.ed = f.Session(t, f.mk, "editor")
	f.allowEdit(t, f.ed)
	q, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Blue?", RetryID: "byeditor"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	f.Clock.Advance(time.Minute)
	_, next := f.Session(t, f.mk, "next")
	resp, err := f.Library.Responses(ctx, next)
	mustOK(t, err)
	if !strings.Contains(resp.NextStep, f.art) || strings.Count(resp.NextStep, f.art) != 1 {
		t.Fatalf("the editor's unread answer is named once: %s", resp.NextStep)
	}
}

// A session knows its own folder also when more sessions started after it
// than an empty inbox looks through.
func TestLeftUnreadKnowsItsFolderBesideManyLaterSessions(t *testing.T) {
	f := setup(t)
	blog, shop := sessionAt(t, f, "blog", "/w/blog", "blog"), sessionAt(t, f, "shop-0", "/w/shop", "shop")
	f.Clock.Advance(time.Minute)
	f.a = sessionAt(t, f, "shop-1", "/w/shop", "shop")
	asked := askedAndAnswered(t, f)
	for i := range 49 {
		f.Clock.Advance(time.Second)
		sessionAt(t, f, "later-"+strconv.Itoa(i), "/w/notes", "notes")
	}
	for name, c := range map[string]struct {
		a    library.Actor
		told bool
	}{"the same folder": {shop, true}, "another project": {blog, false}} {
		resp, err := f.Library.Responses(ctx, c.a)
		mustOK(t, err)
		if strings.Contains(resp.NextStep, asked.ThreadID) != c.told {
			t.Errorf("%s: told %v, want %v: %q", name, !c.told, c.told, resp.NextStep)
		}
	}
}
