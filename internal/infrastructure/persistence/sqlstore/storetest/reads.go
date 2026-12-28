package storetest

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testPickUpAndTakeBack: a reply is taken back only while undelivered, and
// marked delivered only while it exists; whichever comes first wins.
func testPickUpAndTakeBack(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	for i, id := range []string{"r_1", "r_2"} {
		must(t, r.CreateReply(ctx, &library.Reply{ID: id, Owner: owner, ThreadID: th.ID, SessionID: sID, Kind: librarydomain.ReplyNote,
			Seq: int64(i + 1), CreatedAt: t0}))
	}
	if ok, err := r.MarkReplyDelivered(ctx, owner, "r_1", t0); err != nil || !ok {
		t.Fatalf("first pick-up: %v %v", ok, err)
	}
	if ok, _ := r.MarkReplyDelivered(ctx, owner, "r_1", t0.Add(time.Hour)); ok {
		t.Fatal("a reply is picked up once")
	}
	if ok, err := r.TakeBackReply(ctx, owner, "r_1"); err != nil || ok {
		t.Fatalf("a picked-up reply stays: %v %v", ok, err)
	}
	if ok, err := r.TakeBackReply(ctx, "o_other", "r_2"); err != nil || ok {
		t.Fatalf("another owner's reply: %v %v", ok, err)
	}
	if ok, err := r.TakeBackReply(ctx, owner, "r_2"); err != nil || !ok {
		t.Fatalf("take back: %v %v", ok, err)
	}
	_, err := r.GetReply(ctx, owner, "r_2")
	wantNotFound(t, err)
	if ok, _ := r.MarkReplyDelivered(ctx, owner, "r_2", t0); ok {
		t.Fatal("a reply taken back can't be picked up")
	}
}

// testReviewsAndReads: a review question keeps its flag; the versions a
// session read are kept at their highest, and newer ones are listed.
func testReviewsAndReads(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Copy rules", t0)
	must(t, r.CreateThread(ctx, th))
	q := &library.Question{ID: "q_1", Owner: owner, ThreadID: th.ID, SessionID: sID, Text: "OK?", Status: librarydomain.QuestionOpen,
		Review: true, RetryID: "q1", CreatedAt: t0}
	must(t, r.CreateQuestion(ctx, q))
	if got, err := r.GetQuestion(ctx, owner, "q_1"); err != nil || !got.Review {
		t.Fatalf("review round trip: %+v %v", got, err)
	}
	reader := permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: "s_reader"}
	must(t, r.RecordRead(ctx, owner, reader.SessionID, library.ReadVersion{ArtifactID: th.ID, Version: 2}, t0))
	must(t, r.RecordRead(ctx, owner, reader.SessionID, library.ReadVersion{ArtifactID: th.ID, Version: 1}, t0))
	th.NextSeq = 3 // two posts: version 2, which the reader has
	must(t, r.UpdateThread(ctx, th))
	if ups, err := r.ArtifactUpdates(ctx, reader, 10); err != nil || len(ups) != 0 {
		t.Fatalf("nothing newer than version 2: %+v %v", ups, err)
	}
	th.NextSeq = 5
	must(t, r.UpdateThread(ctx, th))
	ups, err := r.ArtifactUpdates(ctx, reader, 10)
	if err != nil || len(ups) != 1 || ups[0].ID != th.ID || ups[0].Known != 2 || ups[0].NextSeq != 5 || ups[0].MachineName != "vm-03" {
		t.Fatalf("version 4 is newer: %+v %v", ups, err)
	}
	if other, _ := r.ArtifactUpdates(ctx, permissiondomain.Viewer{Owner: "o_other", MachineID: mID, SessionID: reader.SessionID}, 10); len(other) != 0 {
		t.Fatal("another owner sees nothing")
	}
	checkInboxState(t, r, reader)
	must(t, r.RecordRead(ctx, owner, reader.SessionID, library.ReadVersion{ArtifactID: th.ID, Version: 4}, t0))
	if ups, _ := r.ArtifactUpdates(ctx, reader, 10); len(ups) != 0 {
		t.Fatalf("read up to date: %+v", ups)
	}
	if _, has, _ := r.InboxState(ctx, reader); has {
		t.Fatal("nothing newer to report")
	}
}

// testQuestionsAreNoVersions: a post that is only a question has a number of
// its own, but the agents' list and what is new of what they read go by the
// latest version.
func testQuestionsAreNoVersions(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Copy rules", t0)
	must(t, r.CreateThread(ctx, th))
	post := func(question bool) {
		t.Helper()
		seq := th.NextSeq
		must(t, r.CreatePost(ctx, &library.Post{ID: fmt.Sprintf("p_%d", seq), Owner: owner, ThreadID: th.ID, Seq: seq, SessionID: sID,
			RetryID: fmt.Sprintf("r%d", seq), CreatedAt: t0, Question: question}))
		th.NextSeq++
		must(t, r.UpdateThread(ctx, th))
	}
	reader := permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: "s_reader"}
	must(t, r.RecordRead(ctx, owner, "s_reader", library.ReadVersion{ArtifactID: th.ID, Version: 1}, t0))
	check := func(after string, version int, isNews bool) {
		t.Helper()
		list, err := r.AgentList(ctx, reader, 10)
		if err != nil || len(list) != 1 || list[0].LatestVersion != version {
			t.Fatalf("%s: listed %+v %v, want version %d", after, list, err, version)
		}
		ups, err := r.ArtifactUpdates(ctx, reader, 10)
		if err != nil || (len(ups) == 1) != isNews || isNews && ups[0].LatestVersion != version {
			t.Fatalf("%s: updates %+v %v, want version %d: %v", after, ups, err, version, isNews)
		}
		if _, has, err := r.InboxState(ctx, reader); err != nil || has != isNews {
			t.Fatalf("%s: something new %v %v, want %v", after, has, err, isNews)
		}
	}
	post(true)
	check("a question", 0, false)
	post(false)
	check("a version", 2, true)
	must(t, r.RecordRead(ctx, owner, "s_reader", library.ReadVersion{ArtifactID: th.ID, Version: 2}, t0))
	post(true)
	check("a question after what was read", 2, false)
	post(false)
	post(true)
	check("another version and a question", 4, true)
}

// checkInboxState: reader has a newer version to hear of; a new session has
// neither a cursor nor anything to hear of.
func checkInboxState(t *testing.T, r library.Repo, reader permissiondomain.Viewer) {
	t.Helper()
	must(t, r.SetCursor(ctx, reader.SessionID, 7))
	if cur, has, err := r.InboxState(ctx, reader); err != nil || cur != 7 || !has {
		t.Fatalf("inbox state: %d %v %v", cur, has, err)
	}
	if cur, has, err := r.InboxState(ctx, permissiondomain.Viewer{Owner: owner, MachineID: reader.MachineID, SessionID: "s_new"}); err != nil || cur != 0 || has {
		t.Fatalf("a new session's inbox state: %d %v %v", cur, has, err)
	}
}
