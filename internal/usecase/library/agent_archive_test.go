package library_test

// Agents archiving work: whose they may, what stops them, how it comes back
// and what retention leaves alone.

import (
	"errors"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const day = 24 * time.Hour

func (f *fixture) archived(t *testing.T, id string) bool {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, id)
	must(t, err)
	return v.Thread.Status == librarydomain.ThreadArchived
}

// refused checks that a can't archive id, for a reason of this kind.
func (f *fixture) refused(t *testing.T, a library.Actor, id string, kind kernel.Kind) {
	t.Helper()
	if err := f.Library.Archive(ctx, a, id); !kernel.Is(err, kind) {
		t.Fatalf("archive %s: %v, want %v", id, err, kind)
	}
	if v, err := f.Library.ThreadView(ctx, f.owner, id); err == nil && v.Thread.Status == librarydomain.ThreadArchived {
		t.Fatalf("%s was archived although it was refused", id)
	}
}

func (f *fixture) allowOthers(t *testing.T) {
	t.Helper()
	set, err := f.Library.SetAgentsArchiveOthers(ctx, f.owner, true)
	must(t, err)
	if !set.AgentsArchiveOthers {
		t.Fatal("the setting didn't stay on")
	}
}

func (f *fixture) neighbour(t *testing.T) library.Actor {
	t.Helper()
	_, b := f.Session(t, f.mk, "session-2")
	return b
}

func (f *fixture) setStatus(t *testing.T, id, status string) {
	t.Helper()
	must(t, f.Library.SetThreadStatus(ctx, f.owner, id, library.ThreadStatusInput{Status: status}))
}

func TestAgentArchivesItsOwnWork(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Draft one")
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	f.Clock.Advance(time.Minute)
	must(t, f.Library.Archive(ctx, f.a, id))
	v, err := f.Library.ThreadView(ctx, f.owner, id)
	must(t, err)
	at := kernel.Millis(f.Clock.Now())
	if v.Thread.Status != librarydomain.ThreadArchived || v.ArchivedBy == nil || v.ArchivedBy.Agent != "claude-code" || v.ArchivedBy.At != at {
		t.Fatalf("view: %s %+v", v.Thread.Status, v.ArchivedBy)
	}
	if ev := <-sub.C; ev.Kind != eventlogdomain.EventThreadStatus {
		t.Fatalf("event %+v", ev)
	}
	rows := f.page(t, library.Query{Also: librarydomain.AlsoArchived}).Items
	if len(rows) != 1 || rows[0].ArchivedBy == nil || rows[0].ArchivedBy.Agent != "claude-code" || rows[0].ArchivedBy.At != at {
		t.Fatalf("row in Archived: %+v", rows)
	}
	// Again changes nothing, not even the time.
	f.Clock.Advance(time.Hour)
	must(t, f.Library.Archive(ctx, f.a, id))
	if v, _ := f.Library.ThreadView(ctx, f.owner, id); v.ArchivedBy.At != at {
		t.Fatalf("archiving again moved the time to %d", v.ArchivedBy.At)
	}
}

// A session doesn't inherit the work of an earlier one, not even the same
// agent's on the same machine after /clear: it needs the setting.
func TestLaterSessionNeedsTheSettingToo(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Before the clear")
	b := f.neighbour(t)
	f.Clock.Advance(24 * time.Hour)
	f.refused(t, b, id, kernel.KindForbidden)
	f.allowOthers(t)
	must(t, f.Library.Archive(ctx, b, id))
	if !f.archived(t, id) {
		t.Fatal("not archived")
	}
}

func TestOtherAgentsWorkNeedsTheSetting(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Theirs")
	b := f.neighbour(t)
	if set, err := f.Library.Retention(ctx, f.owner); err != nil || set.AgentsArchiveOthers {
		t.Fatalf("the setting must be off by default: %+v %v", set, err)
	}
	f.refused(t, b, id, kernel.KindForbidden)
	f.allowOthers(t)
	must(t, f.Library.Archive(ctx, b, id))
	if !f.archived(t, id) {
		t.Fatal("not archived")
	}
}

// The setting reaches only what the agent may read; what it can't see looks
// like a missing id.
func TestArchivingOthersNeedsReading(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Theirs")
	f.allowOthers(t)
	_, far := f.Session(t, f.Machine(t, "laptop"), "far")
	f.refused(t, far, id, kernel.KindForbidden)
	f.refused(t, far, "t_missing", kernel.KindNotFound)
	f.setLevel(t, permissiondomain.LevelOwnWork)
	hidden := f.Library.Archive(ctx, far, id)
	if _, err := f.Library.ReadArtifact(ctx, far, id, ""); kernel.Is(err, kernel.KindNotFound) != kernel.Is(hidden, kernel.KindNotFound) || hidden == nil {
		t.Fatalf("archive says %v where open says %v", hidden, err)
	}
}

func TestOwnersWorkIsNeverArchivedByAgents(t *testing.T) {
	f := setup(t)
	f.allowOthers(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	f.refused(t, f.a, f.canvas(t, "Plan", "body").ArtifactID, kernel.KindForbidden)
	f.refused(t, f.a, f.upload(t, "Photo", "%PDF-1").ArtifactID, kernel.KindForbidden)
}

// An answer nobody has read yet stops archiving until its session read it, or
// ended and never will.
func TestAnUnreadAnswerStopsArchiving(t *testing.T) {
	for _, ends := range []bool{false, true} {
		f := setup(t)
		f.allowOthers(t)
		asked := askedAndAnswered(t, f)
		b := f.neighbour(t)
		f.refused(t, f.a, asked.ThreadID, kernel.KindConflict)
		f.refused(t, b, asked.ThreadID, kernel.KindConflict)
		if ends {
			must(t, f.Access.RevokeSession(ctx, f.owner, f.a.SessionID))
		} else {
			resp, err := f.Library.Responses(ctx, f.a)
			must(t, err)
			must(t, f.Library.Ack(ctx, f.a, resp.Cursor))
		}
		must(t, f.Library.Archive(ctx, b, asked.ThreadID))
		if !f.archived(t, asked.ThreadID) {
			t.Fatalf("not archived; its session ended: %v", ends)
		}
	}
}

func TestUnsentWordsStopArchiving(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Read me")
	must(t, f.Library.SetUnsent(ctx, f.owner, id, "phone", true))
	must(t, f.Library.SetUnsent(ctx, f.owner, id, "laptop", true))
	f.refused(t, f.a, id, kernel.KindConflict)
	// One device sending its words doesn't speak for the other.
	must(t, f.Library.SetUnsent(ctx, f.owner, id, "phone", false))
	f.refused(t, f.a, id, kernel.KindConflict)
	must(t, f.Library.SetUnsent(ctx, f.owner, id, "laptop", false))
	must(t, f.Library.Archive(ctx, f.a, id))
	if err := f.Library.SetUnsent(ctx, f.owner, "t_missing", "phone", true); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("unsent on a missing artifact: %v", err)
	}
}

// A browser that never comes back doesn't hold the artifact for ever.
func TestUnsentMarkRunsOut(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Read me")
	must(t, f.Library.SetUnsent(ctx, f.owner, id, "phone", true))
	f.Clock.Advance(library.UnsentFor - time.Minute)
	f.refused(t, f.a, id, kernel.KindConflict)
	f.Clock.Advance(time.Minute)
	must(t, f.Library.Archive(ctx, f.a, id))
}

// A question goes out of sight with its artifact, and an answer to it may
// wait on a device that is offline: any open one stops every agent, also the
// one that asked.
func TestOpenQuestionStopsArchiving(t *testing.T) {
	f := setup(t)
	f.allowOthers(t)
	b := f.neighbour(t)
	for _, review := range []bool{false, true} {
		id := f.post(t, "Shared")
		out, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: id, Text: "Keep it?", Review: review, RetryID: "q-" + id})
		must(t, err)
		f.refused(t, f.a, id, kernel.KindConflict)
		f.refused(t, b, id, kernel.KindConflict)
		answer := library.AnswerInput{Text: "yes"}
		if review {
			answer = library.AnswerInput{Verdict: librarydomain.VerdictApprove}
		}
		_, err = f.Library.Answer(ctx, f.owner, out.QuestionID, answer)
		must(t, err)
		resp, err := f.Library.Responses(ctx, f.a)
		must(t, err)
		must(t, f.Library.Ack(ctx, f.a, resp.Cursor))
		must(t, f.Library.Archive(ctx, f.a, id))
	}
}

func TestBringingBackRestoresHowItWas(t *testing.T) {
	f := setup(t)
	unread, read := f.post(t, "Unread"), f.post(t, "Read")
	_, err := f.Library.Done(ctx, f.a, read, "done")
	must(t, err)
	f.Clock.Advance(time.Second)
	must(t, f.Library.MarkRead(ctx, f.owner, read))
	for _, c := range []struct {
		id, status string
		unread     bool
	}{{unread, librarydomain.ThreadActive, true}, {read, librarydomain.ThreadReady, false}} {
		f.Clock.Advance(time.Minute)
		must(t, f.Library.Archive(ctx, f.a, c.id))
		v, err := f.Library.ThreadView(ctx, f.owner, c.id)
		must(t, err)
		if v.Thread.Unread != c.unread {
			t.Fatalf("archiving changed unread to %v", v.Thread.Unread)
		}
		f.Clock.Advance(time.Minute)
		f.setStatus(t, c.id, librarydomain.ThreadActive)
		v, err = f.Library.ThreadView(ctx, f.owner, c.id)
		must(t, err)
		if v.Thread.Status != c.status || v.Thread.Unread != c.unread || v.ArchivedBy != nil {
			t.Fatalf("brought back as %s, unread %v, %+v; want %s, %v", v.Thread.Status, v.Thread.Unread, v.ArchivedBy, c.status, c.unread)
		}
	}
}

// What the owner archives is theirs, also after an agent had done it before.
func TestOwnersArchiveNamesNoAgent(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Old")
	must(t, f.Library.Archive(ctx, f.a, id))
	f.setStatus(t, id, librarydomain.ThreadActive)
	f.setStatus(t, id, librarydomain.ThreadArchived)
	must(t, f.Library.Archive(ctx, f.a, id))
	v, err := f.Library.ThreadView(ctx, f.owner, id)
	must(t, err)
	if v.Thread.Status != librarydomain.ThreadArchived || v.ArchivedBy != nil {
		t.Fatalf("%s %+v", v.Thread.Status, v.ArchivedBy)
	}
}

// Undoing a delete leaves the artifact archived by the agent.
func TestUndoneDeleteKeepsWhoArchivedIt(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Old")
	must(t, f.Library.Archive(ctx, f.a, id))
	must(t, f.Library.Delete(ctx, f.owner, id))
	f.refused(t, f.a, id, kernel.KindNotFound)
	must(t, f.Library.Restore(ctx, f.owner, id))
	v, err := f.Library.ThreadView(ctx, f.owner, id)
	must(t, err)
	if v.ArchivedBy == nil || v.ArchivedBy.Agent != "claude-code" {
		t.Fatalf("archived by %+v", v.ArchivedBy)
	}
}

// The owner reads this on the artifact they look at, where the button says
// Restore.
func TestApprovingArchivedWorkNamesTheButton(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	must(t, f.Library.Archive(ctx, f.a, id))
	v, err := f.Library.ThreadView(ctx, f.owner, id)
	must(t, err)
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: v.Posts[0].ID, Kind: librarydomain.ReplyVerdict, Verdict: librarydomain.VerdictApprove})
	var e *kernel.Error
	if !errors.As(err, &e) || e.Msg != "this artifact is archived" || e.Fix != "restore it first" {
		t.Fatalf("approve: %v", err)
	}
}
