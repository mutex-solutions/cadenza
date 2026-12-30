package storetest

// Changes to an artifact, its questions and its replies made while an agent
// or the owner changes the same rows: neither may write back what it read
// before the other. The first half puts the other change exactly between the
// read and the write, on both engines; the second lets both run at once.

import (
	"context"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// meanwhile runs change once, inside a transaction of the service, at the
// last moment another transaction could still commit one: right after a plain
// read of what it names, or just before the read that takes the row lock.
type meanwhile struct {
	library.Store
	on     string // "thread", "question", "draft" or "reply"
	change func(library.Repo) error
}

func (m *meanwhile) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return m.Store.InTx(ctx, func(r library.Repo) error { return fn(&meanwhileRepo{Repo: r, m: m}) })
}

func (m *meanwhile) fire(r library.Repo, what string) error {
	if m.on != what || m.change == nil {
		return nil
	}
	change := m.change
	m.change = nil
	return change(r)
}

type meanwhileRepo struct {
	library.Repo
	m *meanwhile
}

func (r *meanwhileRepo) GetThread(ctx context.Context, o kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := r.Repo.GetThread(ctx, o, id)
	return t, firstErr(err, r.m.fire(r.Repo, "thread"))
}

func (r *meanwhileRepo) LatestOpenThread(ctx context.Context, o kernel.OwnerID, sessionID string) (*library.Thread, error) {
	t, err := r.Repo.LatestOpenThread(ctx, o, sessionID)
	return t, firstErr(err, r.m.fire(r.Repo, "thread"))
}

func (r *meanwhileRepo) GetThreadForUpdate(ctx context.Context, o kernel.OwnerID, id string) (*library.Thread, error) {
	if err := r.m.fire(r.Repo, "thread"); err != nil {
		return nil, err
	}
	return r.Repo.GetThreadForUpdate(ctx, o, id)
}

func (r *meanwhileRepo) GetQuestion(ctx context.Context, o kernel.OwnerID, id string) (*library.Question, error) {
	q, err := r.Repo.GetQuestion(ctx, o, id)
	return q, firstErr(err, r.m.fire(r.Repo, "question"))
}

func (r *meanwhileRepo) GetDraft(ctx context.Context, o kernel.OwnerID, id string) (*library.Draft, error) {
	d, err := r.Repo.GetDraft(ctx, o, id)
	return d, firstErr(err, r.m.fire(r.Repo, "draft"))
}

func (r *meanwhileRepo) GetDraftForUpdate(ctx context.Context, o kernel.OwnerID, id string) (*library.Draft, error) {
	if err := r.m.fire(r.Repo, "draft"); err != nil {
		return nil, err
	}
	return r.Repo.GetDraftForUpdate(ctx, o, id)
}

func (r *meanwhileRepo) GetReply(ctx context.Context, o kernel.OwnerID, id string) (*library.Reply, error) {
	rep, err := r.Repo.GetReply(ctx, o, id)
	return rep, firstErr(err, r.m.fire(r.Repo, "reply"))
}

func libraryOver(store library.Store) *library.Service {
	return libraryAt(store, kernel.NewFakeClock(t0))
}

func libraryAt(store library.Store, clock kernel.Clock) *library.Service {
	return library.NewService(library.Deps{Store: store, Files: storedFiles{}, Renderer: plainText{},
		Clock: clock, Publisher: eventlog.NewBus(0)})
}

// agentWork is an agent's artifact with one version, a review of it when
// asked for, and an open plain question.
type agentWork struct {
	a                          library.Actor
	thread, post, review, open string
}

func newAgentWork(t *testing.T, s Store, name string, review bool) agentWork {
	t.Helper()
	mID, sID := seed(t, s)
	w := agentWork{a: library.Actor{Owner: owner, SessionID: sID, MachineID: mID, Agent: "claude-code"}}
	th := library.NewThread(w.a, name, t0)
	seq, err := th.AddPost(t0)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, th))
	w.thread, w.post = th.ID, kernel.NewID("p")
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: w.post, Owner: owner, ThreadID: th.ID, Seq: seq, Title: name, SessionID: sID,
		RetryID: "r1", CreatedAt: t0}))
	lib := libraryOver(s.Library())
	if review {
		out, err := lib.Ask(ctx, w.a, library.AskInput{Text: "ok?", PostID: w.post, Review: true, RetryID: "review"})
		must(t, err)
		w.review = out.QuestionID
	}
	out, err := lib.Ask(ctx, w.a, library.AskInput{Text: "keep?", PostID: w.post, RetryID: "open"})
	must(t, err)
	w.open = out.QuestionID
	return w
}

func testLostUpdates(t *testing.T, s Store) {
	for name, fn := range map[string]func(*testing.T, Store){
		"done, by id":            func(t *testing.T, s Store) { doneKeepsARename(t, s, false) },
		"done, the latest":       func(t *testing.T, s Store) { doneKeepsARename(t, s, true) },
		"done, archived":         doneKeepsAnArchive,
		"answer taken back":      takeBackKeepsARename,
		"agent reply":            agentReplyKeepsDelivery,
		"replace an answered":    replaceKeepsAnAnswer,
		"discard a published":    discardAPublishedDraft,
		"save after rename":      saveAfterRename,
		"first canvas save":      firstSaveAfterRename,
		"agent reply taken back": agentReplyToAReplyThatIsGone,
		"comment in two sends":   queuedCommentInTwoSendsAtOnce,
		"comment sent twice":     commentSentTwiceAtOnce,
		"agent reply, deleted":   agentReplyInADeletedArtifact,
	} {
		t.Run(name, func(t *testing.T) { fn(t, s) })
	}
}

func firstSaveAfterRename(t *testing.T, s Store) {
	old := "Old"
	for _, tc := range []struct {
		base        *string
		title, want string
	}{{&old, old, "Renamed"}, {&old, "Mine", "Mine"}, {nil, old, old}} {
		c := ownerCanvas(t, s, old)
		lib := libraryOver(&meanwhile{Store: s.Library(), on: "thread", change: renameAndCount(c.ID)})
		in := library.DraftInput{ArtifactID: c.ID, Title: tc.title, BaseTitle: tc.base, Body: "typed", BaseVersion: 1}
		d, err := lib.SaveDraft(ctx, owner, in)
		must(t, err)
		got, err := lib.Draft(ctx, owner, d.ID)
		must(t, err)
		if d.Title != tc.want || got.Title != tc.want || got.Body != "typed" || got.BaseVersion != 1 {
			t.Fatalf("first save: %+v, stored %+v, want title %q", d, got, tc.want)
		}
	}
}

func saveAfterRename(t *testing.T, s Store) {
	haveAccount(s, owner)
	saved, err := libraryOver(s.Library()).SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "first"})
	must(t, err)
	lib := libraryOver(&meanwhile{Store: s.Library(), on: "draft", change: func(r library.Repo) error {
		d, err := r.GetDraft(ctx, owner, saved.ID)
		if err != nil {
			return err
		}
		d.Title = "Renamed"
		return r.UpdateDraft(ctx, d)
	}})
	_, err = lib.SaveDraft(ctx, owner, library.DraftInput{ID: saved.ID, Revision: &saved.Revision, Title: "Plan", Body: "second"})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("save across a rename: %v, want conflict", err)
	}
}

// renameAndCount stores a new title and a version number taken meanwhile.
func renameAndCount(id string) func(library.Repo) error {
	return func(r library.Repo) error {
		th, err := r.GetThread(ctx, owner, id)
		if err != nil {
			return err
		}
		th.Title = "Renamed"
		th.NextSeq++
		return r.UpdateThread(ctx, th)
	}
}

func wantRenamed(t *testing.T, s Store, id string) *library.Thread {
	t.Helper()
	th, err := s.Library().GetThread(ctx, owner, id)
	must(t, err)
	if th.Title != "Renamed" || th.NextSeq != 3 {
		t.Fatalf("the other change was undone: title %q, next_seq %d", th.Title, th.NextSeq)
	}
	return th
}

func doneKeepsARename(t *testing.T, s Store, latest bool) {
	w := newAgentWork(t, s, "Plan", false)
	id := w.thread
	if latest {
		id = ""
	}
	lib := libraryOver(&meanwhile{Store: s.Library(), on: "thread", change: renameAndCount(w.thread)})
	_, err := lib.Done(ctx, w.a, id, "finished")
	must(t, err)
	if th := wantRenamed(t, s, w.thread); th.Status != librarydomain.ThreadReady || th.Summary != "finished" {
		t.Fatalf("done was not saved: %+v", th)
	}
}

// An artifact the owner archives while the agent says it is done stays
// archived: done is refused.
func doneKeepsAnArchive(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Plan", false)
	lib := libraryOver(&meanwhile{Store: s.Library(), on: "thread", change: func(r library.Repo) error {
		th, err := r.GetThread(ctx, owner, w.thread)
		if err != nil {
			return err
		}
		return firstErr(th.SetStatus(librarydomain.ThreadArchived, t0), r.UpdateThread(ctx, th))
	}})
	if _, err := lib.Done(ctx, w.a, w.thread, "finished"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("done on an artifact archived meanwhile: %v, want a conflict", err)
	}
}

func takeBackKeepsARename(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Plan", true)
	rep, err := libraryOver(s.Library()).Answer(ctx, owner, w.review, library.AnswerInput{Verdict: librarydomain.VerdictApprove, PostID: w.post})
	must(t, err)
	lib := libraryOver(&meanwhile{Store: s.Library(), on: "thread", change: func(r library.Repo) error {
		th, err := r.GetThread(ctx, owner, w.thread)
		if err != nil {
			return err
		}
		th.Title = "Renamed"
		return r.UpdateThread(ctx, th)
	}})
	must(t, lib.TakeBack(ctx, owner, rep.ReplyID))
	th, err := s.Library().GetThread(ctx, owner, w.thread)
	must(t, err)
	if th.Title != "Renamed" || th.Status != librarydomain.ThreadActive {
		t.Fatalf("the rename or taking back the verdict was undone: %q %s", th.Title, th.Status)
	}
}

func agentReplyKeepsDelivery(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Plan", false)
	note, err := libraryOver(s.Library()).AddReply(ctx, owner, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "hi"})
	must(t, err)
	lib := libraryOver(&meanwhile{Store: s.Library(), on: "reply", change: func(r library.Repo) error {
		_, err := r.MarkReplyDelivered(ctx, owner, note.ReplyID, t0)
		return err
	}})
	must(t, lib.AgentReply(ctx, w.a, note.ReplyID, "answer"))
	rep, err := s.Library().GetReply(ctx, owner, note.ReplyID)
	must(t, err)
	if rep.DeliveredAt == nil || rep.AgentReply != "answer" {
		t.Fatalf("delivered %v, answer %q: the agent's answer undid the delivery", rep.DeliveredAt, rep.AgentReply)
	}
}

func agentReplyToAReplyThatIsGone(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Plan", false)
	note, err := libraryOver(s.Library()).AddReply(ctx, owner, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "hi"})
	must(t, err)
	lib := libraryOver(&meanwhile{Store: s.Library(), on: "reply", change: func(r library.Repo) error {
		_, err := r.TakeBackReply(ctx, owner, note.ReplyID)
		return err
	}})
	wantNotFound(t, lib.AgentReply(ctx, w.a, note.ReplyID, "answer"))
}

// One press that reaches the server twice at the same moment stores one
// comment, and both calls name it.
func commentSentTwiceAtOnce(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	works := make([]agentWork, racePairs)
	for p := range works {
		works[p] = newAgentWork(t, s, "Plan", false)
	}
	send := func(ids []string, errs []error) func(int) {
		return func(p int) {
			out, err := lib.AddReply(ctx, owner, library.ReplyInput{PostID: works[p].post, Kind: librarydomain.ReplyNote,
				Text: "hi", SendID: fmt.Sprintf("comment-%d", p)})
			ids[p], errs[p] = out.ReplyID, err
		}
	}
	first, second := make([]string, racePairs), make([]string, racePairs)
	errs, more := make([]error, racePairs), make([]error, racePairs)
	raceSides(send(first, errs), send(second, more))
	mustAll(t, errs, more)
	for p, w := range works {
		stored, err := s.Library().ListReplies(ctx, owner, w.thread)
		must(t, err)
		if first[p] != second[p] || len(stored) != 1 {
			t.Fatalf("pair %d: calls named %s and %s, %d comments stored, want one", p, first[p], second[p], len(stored))
		}
	}
}

// Two tabs show one queue and press Send all at the same moment: the comment
// goes in two sends, is stored once, and both calls name it.
func queuedCommentInTwoSendsAtOnce(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	works := make([]agentWork, racePairs)
	for p := range works {
		works[p] = newAgentWork(t, s, "Plan", false)
	}
	send := func(tab string, ids []string, errs []error) func(int) {
		return func(p int) {
			out, err := lib.SendAnswers(ctx, owner, works[p].thread, library.SendAnswersInput{SendID: fmt.Sprintf("send-%s-%d", tab, p),
				Comments: []library.QueuedComment{{PostID: works[p].post, Kind: librarydomain.ReplyNote, Text: "hi", SendID: fmt.Sprintf("comment-%d", p)}}})
			if errs[p] = err; err == nil {
				ids[p] = out.Replies[0].ReplyID
			}
		}
	}
	first, second := make([]string, racePairs), make([]string, racePairs)
	errs, more := make([]error, racePairs), make([]error, racePairs)
	raceSides(send("one", first, errs), send("two", second, more))
	mustAll(t, errs, more)
	for p, w := range works {
		stored, err := s.Library().ListReplies(ctx, owner, w.thread)
		must(t, err)
		if first[p] != second[p] || len(stored) != 1 {
			t.Fatalf("pair %d: calls named %s and %s, %d comments stored, want one", p, first[p], second[p], len(stored))
		}
	}
}

// beforePolicy has the default policy, and runs do before it gives it.
type beforePolicy struct {
	library.Permissions
	do func() error
}

func (p beforePolicy) Policy(_ context.Context, v permissiondomain.Viewer, _ ...string) (*permissiondomain.Policy, error) {
	return permissiondomain.NewPolicy(v, permissiondomain.PolicyData{Level: permissiondomain.DefaultLevel}), p.do()
}

type noSessions struct{ library.Sessions }

func (noSessions) Session(context.Context, kernel.OwnerID, string) (*accessdomain.AgentSession, error) {
	return nil, kernel.NotFound("no session")
}

// An artifact the owner deletes while the agent replies in it stays gone: the
// reply is refused, and its words are not found.
func agentReplyInADeletedArtifact(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Plan", false)
	note, err := libraryOver(s.Library()).AddReply(ctx, owner, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "hi"})
	must(t, err)
	remove := func(r library.Repo) error {
		th, err := r.GetThread(ctx, owner, w.thread)
		if err != nil {
			return err
		}
		return r.RemoveArtifact(ctx, th, t0)
	}
	// A refused first try rolls back and takes the deletion with it, so the
	// deletion is made for good before the second.
	lib := library.NewService(library.Deps{Store: &meanwhile{Store: s.Library(), on: "thread", change: remove},
		Files: storedFiles{}, Renderer: plainText{}, Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0),
		Permissions: beforePolicy{do: func() error { return s.Library().InTx(ctx, remove) }}, Sessions: noSessions{}})
	err = lib.AgentReply(ctx, w.a, note.ReplyID, "quayside")
	found, ferr := s.Library().LibraryFound(ctx, owner, []string{w.thread}, []string{"quayside"})
	must(t, ferr)
	if len(found) != 0 {
		t.Errorf("the deleted artifact has words in the index again: %+v", found)
	}
	wantNotFound(t, err)
}

func replaceKeepsAnAnswer(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Plan", false)
	lib := libraryOver(&meanwhile{Store: s.Library(), on: "question", change: func(r library.Repo) error {
		q, err := r.GetQuestion(ctx, owner, w.open)
		if err != nil {
			return err
		}
		return firstErr(q.Answer("", "yes", t0), r.CloseQuestion(ctx, q))
	}})
	if _, err := lib.Ask(ctx, w.a, library.AskInput{Text: "better?", Replaces: w.open, RetryID: "q2"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("replacing a question answered meanwhile: %v, want a conflict", err)
	}
	if q, err := s.Library().GetQuestion(ctx, owner, w.open); err != nil || q.Status == librarydomain.QuestionReplaced {
		t.Fatalf("the question was replaced: %+v %v", q, err)
	}
}

// testAgentOwnerRaces runs an agent's done and replacing question against
// the owner's archive and answer at the same moment. The owner's change
// always stands.
func testAgentOwnerRaces(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	works := make([]agentWork, racePairs)
	for i := range works {
		works[i] = newAgentWork(t, s, fmt.Sprintf("Plan %d", i), false)
	}
	asks, answers := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		_, asks[p] = lib.Ask(ctx, works[p].a, library.AskInput{Text: "better?", Replaces: works[p].open, RetryID: "q2"})
	}, func(p int) {
		_, answers[p] = lib.Answer(ctx, owner, works[p].open, library.AnswerInput{Text: "yes"})
	})
	for p, w := range works {
		q, err := s.Library().GetQuestion(ctx, owner, w.open)
		must(t, err)
		if (asks[p] == nil) == (answers[p] == nil) || !kernel.Is(orNil(asks[p], answers[p]), kernel.KindConflict) {
			t.Fatalf("pair %d: replace %v, answer %v; want one to win and one conflict", p, asks[p], answers[p])
		}
		want := librarydomain.QuestionReplaced
		if answers[p] == nil {
			want = librarydomain.QuestionAnswered
		}
		if q.Status != want {
			t.Fatalf("pair %d: the question is %s, want %s", p, q.Status, want)
		}
	}
	dones, archives := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { _, dones[p] = lib.Done(ctx, works[p].a, works[p].thread, "finished") }, func(p int) {
		archives[p] = lib.SetThreadStatus(ctx, owner, works[p].thread, library.ThreadStatusInput{Status: librarydomain.ThreadArchived})
	})
	for p, w := range works {
		must(t, archives[p])
		if dones[p] != nil && !kernel.Is(dones[p], kernel.KindConflict) {
			t.Fatalf("pair %d: done: %v", p, dones[p])
		}
		th, err := s.Library().GetThread(ctx, owner, w.thread)
		must(t, err)
		if th.Status != librarydomain.ThreadArchived {
			t.Fatalf("pair %d: done undid the archive: %s", p, th.Status)
		}
	}
}

// A draft published just before the discard is a version now: the discard
// says the draft is gone and logs nothing.
func discardAPublishedDraft(t *testing.T, s Store) {
	haveAccount(s, owner)
	d, err := libraryOver(s.Library()).SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "v1"})
	must(t, err)
	store := &meanwhile{Store: s.Library(), on: "draft", change: func(r library.Repo) error { return r.DeleteDraft(ctx, owner, d.ID) }}
	wantNotFound(t, discarded(libraryOver(store).DiscardDraft(ctx, owner, d.ID, 0)))
}
