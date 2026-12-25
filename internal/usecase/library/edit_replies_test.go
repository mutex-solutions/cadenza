package library_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// What the owner sends when several agents write to one artifact, what the
// others read of it, and versions of the owner's canvas.

// An answer goes to the session that asked, once, and to nobody else.
func TestAnAnswerGoesToWhoAsked(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	x := f.askAndAnswer(t)
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	askedBy, sentTo := map[string]string{}, map[string]string{}
	for _, q := range v.Questions {
		askedBy[q.ID] = q.AskedBy.SessionID
	}
	for _, r := range v.Replies {
		sentTo[r.ID] = r.To.Machine
	}
	eq(t, "asked by, in the owner's view", askedBy, map[string]string{x.theirs: f.ed.SessionID, x.mine: f.a.SessionID})
	eq(t, "sent to, in the owner's view", sentTo, map[string]string{x.toEditor: "macbook", x.toMaker: "vm-03"})

	// The editor waits on its question and gets its answer; the maker's is
	// not history for it until the maker has picked it up.
	st, _, err := f.Library.QuestionState(ctx, f.ed, x.theirs)
	if err != nil || st.Answer == nil || st.Answer.ID != x.toEditor {
		t.Fatalf("the editor's wait: %+v, %v", st, err)
	}
	eq(t, "the editor picked up", f.pickUp(t, f.ed), []string{x.toEditor})
	d := f.decisions(t, 1)[0]
	eq(t, "before the maker's pickup", []any{d.ID, d.Mine, d.Question}, []any{x.toEditor, true, "Round?"})
	eq(t, "the maker picked up", f.pickUp(t, f.a), []string{x.toMaker})
	eq(t, "delivered twice", len(append(f.pickUp(t, f.a), f.pickUp(t, f.ed)...)), 0)
	d = f.decisions(t, 2)[0]
	eq(t, "the maker's answer as history", []any{d.ID, d.Mine, d.Text, d.Question, d.ForMachine}, []any{x.toMaker, false, "blue", "Blue?", "vm-03"})
	// History is for those who write there.
	reader := f.reader(t)
	c, err := f.Library.ReadArtifact(ctx, reader, f.art, "")
	mustOK(t, err)
	eq(t, "a reader", []any{c.Decisions == nil, c.CanEdit}, []any{true, false})
	eq(t, "a reader's inbox", len(f.pickUp(t, reader)), 0)
}

// Afterwards an editor reads what the owner decided: a no, a change, a skip
// and the remark never look like an answer without words.
func TestAnEditorReadsWhatWasDecided(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	p := func(text string) library.PostQuestion {
		return library.PostQuestion{Text: text, Proposal: "Call it Pay"}
	}
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: "asks", BaseVersion: 1, Attachments: note("two"),
		Questions: []library.PostQuestion{p("No?"), p("Yes?"), p("Else?"), {Text: "Later?"}}})
	mustOK(t, err)
	for i, in := range []library.AnswerInput{
		{Decision: librarydomain.DecisionReject},
		{Decision: librarydomain.DecisionApprove, Note: "Good"},
		{Decision: librarydomain.DecisionChange, Text: "Call it Checkout"},
		{Skip: true},
	} {
		_, err := f.Library.Answer(ctx, f.owner, out.QuestionIDs[i], in)
		mustOK(t, err)
	}
	f.pickUp(t, f.a)
	want := [][]any{{"No?", "reject", "", "", false}, {"Yes?", "approve", "", "Good", false},
		{"Else?", "change", "Call it Checkout", "", false}, {"Later?", "", "", "", true}}
	for i, d := range f.decisions(t, len(want)) {
		eq(t, "what the editor reads", []any{d.Question, d.Decision, d.Text, d.Note, d.Skipped}, want[i])
	}
}

// asked is a question of the maker and one of the editor, both answered.
type asked struct{ mine, theirs, toMaker, toEditor string }

func (f *together) askAndAnswer(t *testing.T) asked {
	t.Helper()
	mine, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Blue?", RetryID: "q1"})
	mustOK(t, err)
	theirs, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Round?", RetryID: "q2"})
	mustOK(t, err)
	toMaker, err := f.Library.Answer(ctx, f.owner, mine.QuestionID, library.AnswerInput{Text: "blue"})
	mustOK(t, err)
	toEditor, err := f.Library.Answer(ctx, f.owner, theirs.QuestionID, library.AnswerInput{Text: "round"})
	mustOK(t, err)
	if toMaker.To == nil || toEditor.To == nil {
		t.Fatalf("answers went to %+v and %+v", toMaker.To, toEditor.To)
	}
	eq(t, "the maker's answer went to", []any{toMaker.To.SessionID, toMaker.To.Machine}, []any{f.a.SessionID, "vm-03"})
	eq(t, "the editor's answer went to", []any{toEditor.To.SessionID, toEditor.To.Machine, toEditor.To.Ended}, []any{f.ed.SessionID, "macbook", false})
	return asked{mine.QuestionID, theirs.QuestionID, toMaker.ReplyID, toEditor.ReplyID}
}

// decisions are the owner's earlier decisions the editor reads, n of them.
func (f *together) decisions(t *testing.T, n int) []library.Decision {
	t.Helper()
	c, err := f.Library.ReadArtifact(ctx, f.ed, f.art, "")
	if err != nil || len(c.Decisions) != n {
		t.Fatalf("the editor reads %d decisions, want %d: %+v, %v", len(c.Decisions), n, c.Decisions, err)
	}
	return c.Decisions
}

// reader is a session on a third computer that the owner lets read.
func (f *together) reader(t *testing.T) library.Actor {
	t.Helper()
	_, reader := f.Session(t, f.Machine(t, "desk"), "session-r")
	_, err := f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: f.art, Scope: permissiondomain.ScopeSession, SubjectID: reader.SessionID})
	mustOK(t, err)
	return reader
}

// A comment goes to the session that made the version; when that one can't
// edit any more, to the session that holds the artifact; or to the session
// the owner names, if it can edit.
func TestACommentGoesToWhoMadeTheVersion(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	two, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	one := f.firstPost(t)
	comment := func(post, session string) (library.ReplyOutput, error) {
		return f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyNote, Text: "see", SessionID: session})
	}
	onTwo, err := comment(two.PostID, "")
	mustOK(t, err)
	onOne, err := comment(one, "")
	mustOK(t, err)
	named, err := comment(one, f.ed.SessionID)
	mustOK(t, err)
	eq(t, "comments went to", []string{onTwo.To.SessionID, onOne.To.SessionID, named.To.SessionID}, []string{f.ed.SessionID, f.a.SessionID, f.ed.SessionID})
	eq(t, "the editor picked up", f.pickUp(t, f.ed), []string{onTwo.ReplyID, named.ReplyID})
	reader := f.reader(t)
	for _, who := range []string{reader.SessionID, "s_nobody"} {
		_, err := comment(one, who)
		wantKind(t, "a comment for "+who+", which can't edit", err, kernel.KindInvalid, "")
	}
	grants, _ := f.Permission.Grants(ctx, f.owner)
	for _, g := range grants.Grants {
		if g.CanEdit {
			mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, g.ID))
		}
	}
	// The editor is gone: nothing is sent until the owner says who gets it.
	replies := len(f.replies(t))
	_, err = comment(two.PostID, "")
	var ke *kernel.Error
	if !kernel.Is(err, kernel.KindConflict) || !errors.As(err, &ke) || ke.ArtifactID != f.art || len(f.replies(t)) != replies {
		t.Fatalf("a comment for a removed editor: %v", err)
	}
	after, err := comment(two.PostID, f.a.SessionID)
	if err != nil || after.To.SessionID != f.a.SessionID {
		t.Fatalf("sent to the maker instead: %+v, %v", after.To, err)
	}
	eq(t, "a removed editor picked up", len(f.pickUp(t, f.ed)), 0)
}

func (f *together) replies(t *testing.T) []library.ReplyView {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	return v.Replies
}

// An answer for an editor that was removed is refused too, and what the
// artifact's own agent asked before it started again goes to its new session.
func TestAnAnswerForAGoneAsker(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	theirs, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Round?", RetryID: "q1"})
	mustOK(t, err)
	mine, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Blue?", RetryID: "q2"})
	mustOK(t, err)
	grants, _ := f.Permission.Grants(ctx, f.owner)
	mustOK(t, f.Permission.SetGrantEdit(ctx, f.owner, grants.Grants[0].ID, permission.GrantEditInput{}))
	if _, err := f.Library.Answer(ctx, f.owner, theirs.QuestionID, library.AnswerInput{Text: "round"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an answer for an editor switched to reading: %v", err)
	}
	if v, _ := f.Library.ThreadView(ctx, f.owner, f.art); len(v.Replies) != 0 || v.Questions[0].Status != librarydomain.QuestionOpen {
		t.Fatalf("the refused answer left something: %+v", v.Replies)
	}
	sent, err := f.Library.Answer(ctx, f.owner, theirs.QuestionID, library.AnswerInput{Text: "round", SessionID: f.a.SessionID})
	if err != nil || sent.To.SessionID != f.a.SessionID {
		t.Fatalf("sent to the maker: %+v, %v", sent.To, err)
	}
	// The maker's agent started again: its question stays the first
	// session's, and when that one ended the owner chooses.
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(24 * time.Hour)
	f.allowEdit(t, next)
	_, err = f.post(next, "two", 1)
	mustOK(t, err)
	mustOK(t, f.Access.RevokeSession(ctx, f.owner, f.a.SessionID))
	if _, err := f.Library.Answer(ctx, f.owner, mine.QuestionID, library.AnswerInput{Text: "blue"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an answer for a session that ended: %v", err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, mine.QuestionID, library.AnswerInput{Text: "blue", SessionID: f.a.SessionID}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("choosing the session that ended: %v", err)
	}
	own, err := f.Library.Answer(ctx, f.owner, mine.QuestionID, library.AnswerInput{Text: "blue", SessionID: next.SessionID})
	if err != nil || own.To.SessionID != next.SessionID {
		t.Fatalf("the owner chose the new session: %+v, %v", own.To, err)
	}
}

// A correction goes to the session that got the first answer, and nowhere else.
func TestACorrectionFollowsTheAnswer(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	q, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Round?", Choices: []string{"yes", "no"}, RetryID: "q"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Choice: "yes"})
	mustOK(t, err)
	f.pickUp(t, f.ed)
	if _, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Choice: "no", Again: true, SessionID: f.a.SessionID}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a correction for another agent: %v", err)
	}
	fix, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Choice: "no", Again: true})
	if err != nil || fix.To == nil || fix.To.SessionID != f.ed.SessionID {
		t.Fatalf("the correction: %+v, %v", fix, err)
	}
	if got := f.pickUp(t, f.ed); !slices.Equal(got, []string{fix.ReplyID}) {
		t.Fatalf("the editor picked up %v", got)
	}
	if got := f.pickUp(t, f.a); len(got) != 0 {
		t.Fatalf("the maker picked up %v", got)
	}
}

// The owner's notification of a version names the agent that added it.
func TestTheNotificationNamesWhoAdded(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	two, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	info, err := f.Library.Describe(ctx, eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventPostAdded, ThreadID: f.art, RefID: two.PostID})
	if err != nil || info.Machine != "macbook" {
		t.Fatalf("an editor's version: %+v, %v", info, err)
	}
	three, err := f.post(f.a, "three", 2)
	mustOK(t, err)
	info, err = f.Library.Describe(ctx, eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventPostAdded, ThreadID: f.art, RefID: three.PostID})
	if err != nil || info.Machine != "vm-03" {
		t.Fatalf("the maker's version: %+v, %v", info, err)
	}
}

// canvasWith is the owner's canvas at version 1 with one picture, and ed
// allowed to edit it.
func canvasWith(t *testing.T) (*together, media.FileRef) {
	t.Helper()
	f := setupTogether(t)
	pic := f.Upload("map.webp", media.TypeWebP, []byte("map-bytes"))
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Notes", Body: "the owner's text", Files: []media.FileRef{pic}})
	mustOK(t, err)
	pub, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
	mustOK(t, err)
	f.art = pub.ArtifactID
	_, err = f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: f.art, Scope: permissiondomain.ScopeSession, SubjectID: f.ed.SessionID, CanEdit: true})
	mustOK(t, err)
	return f, pic
}

func pictures(p library.PostView) []string {
	var out []string
	for _, at := range p.Attachments {
		if at.File != nil {
			out = append(out, at.File.SHA256)
		}
	}
	return out
}

// An agent the owner lets edit adds a version to the owner's canvas: its
// text, the pictures before and its own. The owner's draft is left alone and
// meets the new version when the owner publishes.
func TestAnAgentAddsACanvasVersion(t *testing.T) {
	f, pic := canvasWith(t)
	draft, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: f.art, Title: "Notes", Body: "the owner, typing", BaseVersion: 1})
	mustOK(t, err)

	out, err := f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes, checked", ThreadID: f.art, RetryID: "c2", BaseVersion: 1, Attachments: note("the agent's text")})
	mustOK(t, err)
	eq(t, "the agent's version", out.Version, 2)
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	eq(t, "version 2", []any{len(v.Posts), v.Thread.Title, v.Posts[1].Title, v.Posts[1].Summary, pictures(v.Posts[1])},
		[]any{2, "Notes", "Notes", "the agent's text", []string{pic.SHA256}})
	kept := []string{`the canvas keeps its name "Notes"; only your human renames it, so your title was not used`}
	eq(t, "what the agent hears about its title", out.Warnings, kept)
	again, err := f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes, checked", ThreadID: f.art, RetryID: "c2", BaseVersion: 1, Attachments: note("the agent's text")})
	mustOK(t, err)
	eq(t, "the same call again", []any{again.PostID, again.Warnings}, []any{out.PostID, kept})
	one, two := v.Posts[0].MadeBy, v.Posts[1].MadeBy
	if one == nil || two == nil {
		t.Fatalf("made by %+v and %+v", one, two)
	}
	eq(t, "made by", []any{one.Kind, two.Kind, two.Machine}, []any{permissiondomain.AuthorOwner, permissiondomain.AuthorAgent, "macbook"})

	saved, err := f.Library.Draft(ctx, f.owner, draft.ID)
	mustOK(t, err)
	eq(t, "the owner's draft", []any{saved.Body, saved.Revision}, []any{"the owner, typing", draft.Revision})
	_, err = f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: draft.ID, BaseVersion: 1})
	wantKind(t, "the owner publishing over the agent's version", err, kernel.KindConflict, "")
	pub, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: draft.ID, BaseVersion: 2})
	mustOK(t, err)
	eq(t, "the owner publishing after looking", pub.Version, 3)

	// Now the agent has not seen the owner's version.
	_, err = f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes", ThreadID: f.art, RetryID: "c4", Attachments: note("again")})
	wantKind(t, "the agent over the owner's version", err, kernel.KindConflict, "your human")
	// With pictures the CLI puts the text in the summary.
	more := f.UploadAs(t, f.ed, "chart.webp", media.TypeWebP, []byte("chart-bytes"))
	out, err = f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes", Summary: "with a chart", ThreadID: f.art, RetryID: "c4", BaseVersion: 3,
		Attachments: []library.AttachmentInput{{File: &more}}})
	mustOK(t, err)
	eq(t, "a version with a picture, titled as the canvas", []any{out.Version, len(out.Warnings)}, []any{4, 0})
	v, err = f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	eq(t, "version 4", []any{pictures(v.Posts[3]), v.Posts[3].Summary}, []any{append(pictures(v.Posts[2]), more.SHA256), "with a chart"})
}

// A canvas takes a version and nothing else from an agent.
func TestACanvasTakesOnlyVersions(t *testing.T) {
	f, _ := canvasWith(t)
	ui, _ := json.Marshal(map[string]any{"summary": "x", "changes": []string{"y"}})
	for name, in := range map[string]library.ShowInput{
		"a review":         {Title: "Notes", ThreadID: f.art, RetryID: "r", BaseVersion: 1, Review: true, Attachments: note("text")},
		"another template": {Title: "Notes", ThreadID: f.art, RetryID: "t", BaseVersion: 1, Attachments: []library.AttachmentInput{{Template: "ui-change", Data: ui}}},
		"two notes":        {Title: "Notes", ThreadID: f.art, RetryID: "n", BaseVersion: 1, Attachments: append(note("one"), note("two")...)},
		"no text":          {Title: "Notes", ThreadID: f.art, RetryID: "e", BaseVersion: 1},
	} {
		if _, err := f.Library.Show(ctx, f.ed, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "May I?", RetryID: "q"}); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a question on the canvas: %v", err)
	}
	if _, err := f.Library.Done(ctx, f.ed, f.art, ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("finishing the canvas: %v", err)
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Notes", ThreadID: f.art, RetryID: "x", BaseVersion: 1, Attachments: note("text")}); err == nil {
		t.Fatal("an agent without Can edit added a canvas version")
	}
	if f.versions(t) != 1 {
		t.Fatal("a refused post was stored")
	}
}

// The owner's access list names the session that made an agent's artifact,
// which edits without a grant. It stays the maker when its agent's next
// session is let to edit.
func TestAccessNamesTheMaker(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	acc := f.access(t)
	if acc.Maker == nil || acc.Maker.Agent == "" {
		t.Fatalf("the maker: %+v", acc.Maker)
	}
	eq(t, "the maker", []any{acc.Maker.SessionID, acc.Maker.Machine, acc.Maker.Ended}, []any{f.a.SessionID, "vm-03", false})
	eq(t, "the grants", []any{len(acc.Grants), acc.Grants[0].CanEdit}, []any{1, true})
	f.reader(t)
	es := f.access(t).Editors
	eq(t, "how many can edit", len(es), 2)
	eq(t, "who can edit", []any{es[0].SessionID, es[0].By, es[1].SessionID, es[1].By, es[1].Machine},
		[]any{f.a.SessionID, library.EditorMaker, f.ed.SessionID, permissiondomain.EditGrant, "macbook"})
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(24 * time.Hour)
	f.allowEdit(t, next)
	_, err := f.post(next, "two", 1)
	mustOK(t, err)
	eq(t, "the maker after its agent started again", f.access(t).Maker.SessionID, f.a.SessionID)
	canvas, _ := canvasWith(t)
	acc = canvas.access(t)
	eq(t, "the owner's canvas", []any{acc.Maker == nil, len(acc.Editors), acc.Editors[0].SessionID}, []any{true, 1, canvas.ed.SessionID})
	_, err = f.Library.ArtifactAccess(ctx, f.owner, "t_missing")
	wantKind(t, "a missing artifact", err, kernel.KindNotFound, "")
}

func (f *together) access(t *testing.T) library.ArtifactAccess {
	t.Helper()
	acc, err := f.Library.ArtifactAccess(ctx, f.owner, f.art)
	mustOK(t, err)
	return acc
}

// What leaves the library (a copy, a public page, a file) is the content
// alone: it never says which agent made a version.
func TestACopyDoesNotSayWhoMadeIt(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	_, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	snap, err := f.Library.Snapshot(ctx, f.owner, f.art, 0)
	mustOK(t, err)
	raw, err := json.Marshal(snap)
	mustOK(t, err)
	for _, private := range []string{"made_by", "MadeBy", "macbook", "vm-03", f.ed.SessionID, f.a.SessionID, "base_version"} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("the snapshot carries %q: %s", private, raw)
		}
	}
}
