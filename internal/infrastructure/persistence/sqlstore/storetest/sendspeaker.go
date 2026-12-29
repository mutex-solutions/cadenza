package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// One reply stands for what one person sent together: the verdict, else the
// first answer, else the first reply. Another send, another person's with the
// same id, and another artifact's are apart.
func testSendSpeaker(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	one, two := library.NewThread(a, "one", t0), library.NewThread(a, "two", t0)
	must(t, r.CreateThread(ctx, one))
	must(t, r.CreateThread(ctx, two))
	seq := int64(0)
	add := func(id, thread, send string, author kernel.OwnerID, kind, verdict string) *library.Reply {
		seq++
		rep := &library.Reply{ID: id, Owner: owner, ThreadID: thread, SessionID: sID, Kind: kind, Verdict: verdict, SendID: send, Author: author, Seq: seq, CreatedAt: t0}
		must(t, r.CreateReply(ctx, rep))
		return rep
	}
	note, answer := librarydomain.ReplyNote, librarydomain.ReplyAnswer
	add("r_other_thread", two.ID, "send-1", "o_mai", answer, "")
	add("r_other_send", one.ID, "send-2", "o_mai", answer, "")
	add("r_other_person", one.ID, "send-1", "o_bob", answer, "")
	// Ids run against the order sent.
	first := add("r_9", one.ID, "send-1", "o_mai", note, "")
	last := add("r_8", one.ID, "send-1", "o_mai", note, "")
	speaker := func(rep *library.Reply, want string) {
		t.Helper()
		got, err := r.SendSpeaker(ctx, rep)
		must(t, err)
		if got != want {
			t.Errorf("%s stands for the send of %s, want %s", got, rep.ID, want)
		}
	}
	speaker(last, first.ID)
	add("r_7", one.ID, "send-1", "o_mai", answer, "")
	add("r_6", one.ID, "send-1", "o_mai", answer, "")
	speaker(first, "r_7")
	add("r_5", one.ID, "send-1", "o_mai", answer, librarydomain.VerdictApprove)
	speaker(first, "r_5")
	speaker(last, "r_5")
}
