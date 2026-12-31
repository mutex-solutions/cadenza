package storetest

// The inbox picked up at the same moment as the owner takes an approval back.
// On Postgres the two really run side by side; both orders occur.

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// readInbox is the session's inbox, and its acknowledgement as an agent sends
// it: the place and every reply by its id.
func readInbox(t *testing.T, lib *library.Service, a library.Actor) (library.ResponsesOutput, library.AckInput) {
	t.Helper()
	out, err := lib.Responses(ctx, a)
	must(t, err)
	in := library.AckInput{Cursor: out.Cursor}
	for i := range out.Items {
		in.ReplyIDs = append(in.ReplyIDs, out.Items[i].ID)
	}
	return out, in
}

// Exactly one of the two succeeds: the agent has the approval and it stays, or
// it is gone and nothing of that inbox counts as read.
func testInboxAgainstTakeBack(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	works, replies, acks := make([]agentWork, racePairs), make([]string, racePairs), make([]library.AckInput, racePairs)
	for i := range works {
		works[i] = newAgentWork(t, s, fmt.Sprintf("Plan %d", i), true)
		note, err := lib.AddReply(ctx, owner, library.ReplyInput{PostID: works[i].post, Kind: librarydomain.ReplyNote, Text: "first"})
		must(t, err)
		rep, err := lib.Answer(ctx, owner, works[i].review, library.AnswerInput{Verdict: librarydomain.VerdictApprove, PostID: works[i].post})
		must(t, err)
		replies[i] = rep.ReplyID
		var out library.ResponsesOutput
		if out, acks[i] = readInbox(t, lib, works[i].a); len(out.Items) != 2 || out.Items[0].ID != note.ReplyID || out.Items[1].ID != rep.ReplyID {
			t.Fatalf("pair %d: the inbox gives %+v", i, out.Items)
		}
	}
	got, taken := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { got[p] = lib.Acknowledge(ctx, works[p].a, acks[p]) },
		func(p int) { taken[p] = lib.TakeBack(ctx, owner, replies[p]) })
	had := 0
	for p, w := range works {
		out, again := readInbox(t, lib, w.a)
		if got[p] == nil {
			had++
			if !kernel.Is(taken[p], kernel.KindConflict) || len(out.Items) != 0 {
				t.Fatalf("pair %d: the agent has it; taking it back: %v, still new: %+v", p, taken[p], out.Items)
			}
			// The same pick-up from a second program, or again after a lost answer.
			must(t, lib.Acknowledge(ctx, w.a, acks[p]))
			continue
		}
		must(t, taken[p])
		wantNotFound(t, got[p])
		if len(out.Items) != 1 || out.Items[0].Text != "first" {
			t.Fatalf("pair %d: taken back, and the inbox gives %+v", p, out.Items)
		}
		// Another verdict comes in place of it before the inbox is picked up.
		rep, err := lib.Answer(ctx, owner, w.review, library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, PostID: w.post})
		must(t, err)
		must(t, lib.Acknowledge(ctx, w.a, again))
		if out, _ = readInbox(t, lib, w.a); len(out.Items) != 1 || out.Items[0].ID != rep.ReplyID {
			t.Fatalf("pair %d: the other verdict waits: %+v", p, out.Items)
		}
	}
	if had == 0 || had == racePairs {
		t.Errorf("the agent had %d of %d: only one order occurred", had, racePairs)
	}
}

// An older agent names only the place in its inbox. That is accepted as ever,
// also when a reply was taken back since, and a reply that is there counts as
// read.
func testInboxByPlaceOnly(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	w := newAgentWork(t, s, "Plan", true)
	note, err := lib.AddReply(ctx, owner, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "first"})
	must(t, err)
	rep, err := lib.Answer(ctx, owner, w.review, library.AnswerInput{Verdict: librarydomain.VerdictApprove, PostID: w.post})
	must(t, err)
	out, _ := readInbox(t, lib, w.a)
	must(t, lib.TakeBack(ctx, owner, rep.ReplyID))
	must(t, lib.Acknowledge(ctx, w.a, library.AckInput{Cursor: out.Cursor}))
	if err := lib.TakeBack(ctx, owner, note.ReplyID); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("taking back what was read: %v", err)
	}
	if out, _ = readInbox(t, lib, w.a); len(out.Items) != 0 {
		t.Errorf("still new: %+v", out.Items)
	}
}
