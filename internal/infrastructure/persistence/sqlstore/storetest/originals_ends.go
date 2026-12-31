package storetest

// What is left of an artifact opened to other people when it, a person or the
// account ends, and what an export says of it.

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The purge of a deleted artifact leaves nothing of its sharing, and leaves
// another artifact's alone.
func testOriginalPurge(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newFileWorld(s)
	id, _ := w.artifact(t, w.stored(t, "a"))
	other, _ := w.artifact(t, w.stored(t, "b"))
	var xs []library.Reach
	for _, a := range []string{id, other} {
		must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, a, guest)))
		x, _ := reach(t, s, guest, a)
		must(t, w.lib.StarShared(ctx, x, true))
		xs = append(xs, x)
		takeDown(t, s, owner, a)
	}
	must(t, w.lib.Delete(ctx, owner, id))
	if people, err := s.Sharing().ListSharePeople(ctx, owner, id); err != nil || len(people) != 1 || people[0].State != librarydomain.ShareRemoved {
		t.Fatalf("deleted: %+v %v", people, err)
	}
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	for i, want := range []int{0, 1} {
		a := []string{id, other}[i]
		people, err := s.Sharing().ListSharePeople(ctx, owner, a)
		must(t, err)
		marks, err := s.Library().MemberMarks(ctx, xs[i])
		must(t, err)
		if len(people) != want || len(traceOf(t, s, a)) != want || !marks.StarredAt.IsZero() != (want == 1) {
			t.Errorf("artifact %d after the purge: people %+v, trace %+v, marks %+v; want %d of each", i, people, traceOf(t, s, a), marks, want)
		}
	}
}

// Deleting an invited account takes its place and its marks with it; deleting
// the owner's takes everything.
func testOriginalAccountDeleted(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	for _, who := range []kernel.OwnerID{guest, "o_third"} {
		must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, who)))
	}
	x, _ := reach(t, s, guest, id)
	must(t, libraryOver(s.Library()).StarShared(ctx, x, true))
	must(t, s.Library().AddTrace(ctx, library.TraceLine{Owner: owner, ArtifactID: id, By: library.ByPerson(owner), Action: librarydomain.TraceRenamed, At: t0}))
	_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: guest, Email: "eve@example.com", Role: account.RoleMember, Actor: guest, Log: account.Action{ID: "al_1", At: t0}})
	must(t, err)
	people, err := s.Sharing().ListSharePeople(ctx, owner, id)
	must(t, err)
	marks, err := s.Library().MemberMarks(ctx, x)
	must(t, err)
	if len(people) != 1 || people[0].Person != "o_third" || marks != (library.Marks{}) {
		t.Errorf("after the invited account is gone: %+v %+v", people, marks)
	}
	v := pv1
	v.Owner = "o_third"
	req, err := permission.NewRequest(v, id, "read", false, t0)
	must(t, err)
	must(t, s.Permission().CreateRequest(ctx, req))
	_, err = s.Archive().DeleteAccount(ctx, account.Deletion{Owner: owner, Email: "ana@example.com", Role: account.RoleMember, Actor: owner, Log: account.Action{ID: "al_2", At: t0}})
	must(t, err)
	_, err = s.Permission().OpenRequest(ctx, v.Owner, v.SessionID, id)
	wantNotFound(t, err)
	events, err := s.Events().ListEvents(ctx, v.Owner, 0, 10)
	must(t, err)
	if len(events) != 1 || events[0].Kind != eventlogdomain.EventAccessDecided || events[0].RefID != req.ID {
		t.Errorf("member decisions: %+v", events)
	}
	people, err = s.Sharing().ListSharePeople(ctx, owner, id)
	must(t, err)
	if len(people) != 0 || len(traceOf(t, s, id)) != 0 {
		t.Errorf("after the owner's account is gone: %+v %+v", people, traceOf(t, s, id))
	}
}

// A report closes the member's request only when the takedown commits.
func testOriginalTakedownRequests(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Trip", false).thread
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, guest)))
	v := pv1
	v.Owner = guest
	req, err := permission.NewRequest(v, id, "read", false, t0)
	must(t, err)
	must(t, s.Permission().CreateRequest(ctx, req))
	td := sharing.NewTakedowns(s.Sharing(), kernel.NewFakeClock(t0))
	report := account.Report{AccountID: owner, TargetRef: id + "/1/" + string(guest)}
	bus := eventlog.NewBus(0)
	stop := kernel.Conflict("stop")
	for _, rollback := range []bool{true, false} {
		batch := bus.Batch()
		err := eventlog.InTx(ctx, batch, s.Account().InTx, func(r account.Repo) error {
			if err := td.RemoveReported(ctx, r, report, batch); err != nil {
				return err
			}
			if rollback {
				return stop
			}
			return nil
		})
		if rollback && !errors.Is(err, stop) {
			t.Fatal(err)
		}
		if !rollback {
			must(t, err)
		}
		_, err = s.Permission().OpenRequest(ctx, guest, v.SessionID, id)
		if rollback {
			must(t, err)
		} else {
			wantNotFound(t, err)
		}
		events, err := s.Events().ListEvents(ctx, guest, 0, 10)
		must(t, err)
		if rollback && len(events) != 0 || !rollback && (len(events) != 1 || events[0].RefID != req.ID || events[0].Kind != eventlogdomain.EventAccessDecided) {
			t.Fatalf("rollback %v: %+v", rollback, events)
		}
	}
}

// An export names no other account of this server: no people, no trace, no
// author, and no receipt of somebody else's send.
func testOriginalExport(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, guest)))
	must(t, s.Library().CreateAnswerReceipt(ctx, &library.AnswerReceipt{Owner: owner, SendID: "send-0001", ThreadID: id, Fingerprint: "f", Result: "[]", CreatedAt: t0}))
	must(t, s.Access().CreateMachine(ctx, &accessdomain.Machine{ID: "m_approved", Owner: owner, Name: "desk", KeyHash: "k_approved", CreatedAt: t0, LastSeenAt: t0, ApprovedBy: "d_phone"}))
	rows := export(t, s, owner)
	for _, r := range rows["machines"] {
		// An older server refuses a column it doesn't know.
		if _, ok := r["approved_by"]; ok {
			t.Errorf("a computer is exported with the device that approved it: %v", r)
		}
	}
	for table, all := range rows {
		for _, r := range all {
			for col, v := range r {
				if text, ok := v.(string); ok && strings.Contains(text, string(guest)) {
					t.Errorf("%s.%s names the invited person: %q", table, col, text)
				}
				if col == "author_id" || col == "author_agent" {
					t.Errorf("%s carries %s", table, col)
				}
			}
		}
	}
	if len(rows["answer_receipts"]) != 1 {
		t.Errorf("the owner's own receipts: %+v", rows["answer_receipts"])
	}
	for _, table := range []string{"share_people", "share_links", "trace", "member_marks", "member_usage", "artifact_takedowns"} {
		if len(rows[table]) != 0 {
			t.Errorf("%s is exported", table)
		}
	}
	t.Run("import keeps an editor's approval distinct from the owner's", func(t *testing.T) {
		checkImportedApproval(t, s)
	})
}

func checkImportedApproval(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Review", true)
	x := editor(t, s, owner, w.thread, guest)
	_, err := libraryOver(s.Library()).AnswerAs(ctx, x, w.review, library.AnswerInput{Verdict: librarydomain.VerdictApprove, PostID: w.post})
	must(t, err)
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: "p_two", Owner: owner, ThreadID: w.thread, Seq: 2, Title: "Two", Author: guest, AuthorAgent: "private-label", CreatedAt: t0}))
	must(t, s.Library().CreateReply(ctx, &library.Reply{ID: "r_agent", Owner: owner, ThreadID: w.thread, PostID: "p_two", Kind: librarydomain.ReplyNote,
		Text: "by the owner's agent", AuthorAgent: "private-label", Seq: 1 << 40, CreatedAt: t0}))
	moved := export(t, s, owner)
	for _, table := range []string{"posts", "replies"} {
		for _, row := range moved[table] {
			for col, v := range row {
				if col == "author_id" || col == "author_agent" || v == string(guest) || v == "private-label" {
					t.Errorf("%s.%s carries the contributor's identity", table, col)
				}
			}
		}
	}
	tables := tablesOf(moved)
	_, err = s.Archive().DeleteAccount(ctx, account.Deletion{Owner: owner, Email: "ana@example.com", Role: account.RoleMember, Actor: owner, Log: account.Action{ID: "al_move", At: t0}})
	must(t, err)
	must(t, s.Archive().ImportRows(ctx, mover, nil, tables))
	replies, err := s.Library().ListReplies(ctx, mover, w.thread)
	must(t, err)
	if len(replies) != 2 || replies[0].Verdict != librarydomain.VerdictApprove {
		t.Fatal("missing imported approval")
	}
	post, err := s.Library().GetPost(ctx, mover, "p_two")
	must(t, err)
	if post.Author == "" || post.Author == guest || post.AuthorAgent != "" {
		t.Error("import lost anonymous version credit")
	}
	if replies[0].Author == "" {
		t.Error("import credited the editor's approval to the owner")
	}
	if replies[1].Author == "" {
		t.Error("import credited the comment of the owner's agent to the owner")
	}
}

// A send id is read back for its own account only.
func testOriginalReceipts(t *testing.T, s Store) {
	id := newAgentWork(t, s, "Plan", false).thread
	in := &library.AnswerReceipt{Owner: owner, SendID: "send-0001", ThreadID: id, Fingerprint: "f", Result: "[]", CreatedAt: t0}
	must(t, s.Library().CreateAnswerReceipt(ctx, in))
	if err := s.Library().CreateAnswerReceipt(ctx, in); err == nil {
		t.Error("the same send twice is stored twice")
	}
	got, err := s.Library().GetAnswerReceipt(ctx, owner, "", "send-0001")
	must(t, err)
	if got.Fingerprint != "f" {
		t.Errorf("%+v", got)
	}
	_, err = s.Library().GetAnswerReceipt(ctx, guest, "", "send-0001")
	wantNotFound(t, err)
}

// A line is gone with the change it records.
func testOriginalTraceTx(t *testing.T, s Store) {
	id := newAgentWork(t, s, "Plan", false).thread
	before := len(traceOf(t, s, id))
	stop := kernel.Conflict("stop")
	err := s.Library().InTx(ctx, func(r library.Repo) error {
		if err := library.WriteTrace(ctx, r, library.TraceLine{Owner: owner, ArtifactID: id, By: library.ByPerson(owner), Action: librarydomain.TraceRenamed, At: t0}); err != nil {
			return err
		}
		return stop
	})
	if !errors.Is(err, stop) || len(traceOf(t, s, id)) != before {
		t.Errorf("undone with %v, and the trace has %+v", err, traceOf(t, s, id))
	}
	if lines, err := s.Sharing().ListTrace(ctx, guest, id, math.MaxInt64, 10); err != nil || len(lines) != 0 {
		t.Errorf("another account reads %+v %v", lines, err)
	}
}

// A delete beside a star: the star is before it, or refused; none is made on
// an artifact the person was put out of. Both sides end.
func testOriginalRemovedRace(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	ids, xs := make([]string, racePairs), make([]library.Reach, racePairs)
	for i := range ids {
		ids[i] = newAgentWork(t, s, "Plan", false).thread
		must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, ids[i], guest)))
		xs[i], _ = reach(t, s, guest, ids[i])
	}
	starred, deleted := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { starred[p] = lib.StarShared(ctx, xs[p], true) }, func(p int) { deleted[p] = lib.Delete(ctx, owner, ids[p]) })
	mustAll(t, deleted)
	for p, err := range starred {
		m, merr := s.Library().MemberMarks(ctx, xs[p])
		must(t, merr)
		if err != nil {
			wantNotFound(t, err)
		}
		if (err == nil) != !m.StarredAt.IsZero() {
			t.Errorf("pair %d: %v, and the star is %v", p, err, m.StarredAt)
		}
	}
}

// StarsBothWays has two people mark each other's artifact at the same moment.
// Each holds both accounts; wait returns once the second one waits.
func StarsBothWays(t *testing.T, s Store, wait func()) {
	withAccounts(t, s)
	mine := newAgentWork(t, s, "Plan", false).thread
	theirs := library.NewThread(library.Actor{Owner: guest, SessionID: "s_far", MachineID: "m_far"}, "Theirs", t0)
	must(t, s.Library().CreateThread(ctx, theirs))
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, mine, guest)))
	must(t, s.Sharing().SaveSharePerson(ctx, opened(guest, theirs.ID, owner)))
	a, _ := reach(t, s, guest, mine)
	b, _ := reach(t, s, owner, theirs.ID)
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	done, held := make(chan error, 2), make(chan struct{})
	first := library.NewService(library.Deps{Store: &pausedStore{Store: s.Library(), pause: func() { close(held); wait() }}, Files: storedFiles{},
		Renderer: plainText{}, Clock: kernel.NewFakeClock(t0)})
	go func() { done <- first.StarShared(c, a, true) }()
	<-held
	go func() { done <- libraryOver(s.Library()).StarShared(c, b, true) }()
	must(t, <-done)
	must(t, <-done)
}

// pausedStore runs pause once its transaction holds the first account.
type pausedStore struct {
	library.Store
	pause func()
}

func (p *pausedStore) InTx(c context.Context, fn func(library.Repo) error) error {
	return p.Store.InTx(c, func(r library.Repo) error { return fn(&pausedRepo{Repo: r, pause: p.pause}) })
}

type pausedRepo struct {
	library.Repo
	pause func()
}

func (r *pausedRepo) LockOwner(c context.Context, id kernel.OwnerID) error {
	if err := r.Repo.LockOwner(c, id); err != nil {
		return err
	}
	if r.pause != nil {
		r.pause()
		r.pause = nil
	}
	return nil
}
