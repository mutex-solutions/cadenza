package storetest

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testThreadCounts checks the posts and open questions each thread keeps
// count of, as every list and thread row shows them: they follow new posts
// and questions, answers, replacements and dismissals, and transactions that
// roll back.
func testThreadCounts(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	busy, quiet := library.NewThread(a, "busy", t0), library.NewThread(a, "quiet", t0.Add(time.Minute))
	must(t, r.CreateThread(ctx, busy))
	must(t, r.CreateThread(ctx, quiet))
	for i := 1; i <= 3; i++ {
		must(t, r.CreatePost(ctx, &library.Post{ID: fmt.Sprintf("p_%d", i), Owner: owner, ThreadID: busy.ID, Seq: i,
			SessionID: sID, RetryID: fmt.Sprintf("r%d", i), CreatedAt: t0, Question: i > 1}))
	}
	wantQuestionPosts(t, r, busy.ID, 2)
	if p, err := r.GetPost(ctx, owner, "p_1"); err != nil || p.Question {
		t.Fatalf("p_1 is not a question: %+v %v", p, err)
	}
	if p, err := r.GetPost(ctx, owner, "p_2"); err != nil || !p.Question {
		t.Fatalf("p_2 is a question: %+v %v", p, err)
	}
	question := func(id string) *library.Question {
		return &library.Question{ID: id, Owner: owner, ThreadID: busy.ID, SessionID: sID, Text: id, Status: librarydomain.QuestionOpen,
			RetryID: id, CreatedAt: t0}
	}
	q1, q2 := question("q_1"), question("q_2")
	must(t, r.CreateQuestion(ctx, q1))
	must(t, r.CreateQuestion(ctx, q2))
	wantCounts(t, r, busy.ID, 3, 2)
	wantCounts(t, r, quiet.ID, 0, 0)

	must(t, q1.Answer("", "yes", t0))
	must(t, r.UpdateQuestion(ctx, q1))
	must(t, r.UpdateQuestion(ctx, q1)) // saving it again changes nothing
	wantCounts(t, r, busy.ID, 3, 1)

	err := r.InTx(ctx, func(tx library.Repo) error {
		must(t, tx.CreatePost(ctx, &library.Post{ID: "p_9", Owner: owner, ThreadID: busy.ID, Seq: 9, SessionID: sID,
			RetryID: "r9", CreatedAt: t0, Question: true}))
		must(t, q2.ReplaceWith("q_3", t0))
		must(t, tx.UpdateQuestion(ctx, q2))
		return kernel.Conflict("roll back")
	})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("InTx must return fn's error, got %v", err)
	}
	wantCounts(t, r, busy.ID, 3, 1)
	wantQuestionPosts(t, r, busy.ID, 2)

	// Committed: q_2 replaced by a new open q_3, then q_3 dismissed.
	q3 := question("q_3")
	must(t, r.InTx(ctx, func(tx library.Repo) error {
		must(t, tx.CreateQuestion(ctx, q3))
		stored, err := tx.GetQuestion(ctx, owner, q2.ID)
		must(t, err)
		must(t, stored.ReplaceWith(q3.ID, t0))
		return tx.UpdateQuestion(ctx, stored)
	}))
	wantCounts(t, r, busy.ID, 3, 1)
	must(t, q3.Dismiss(t0))
	must(t, r.UpdateQuestion(ctx, q3))
	wantCounts(t, r, busy.ID, 3, 0)
}

// wantQuestionPosts checks how many of a thread's posts its library row
// counts as questions.
func wantQuestionPosts(t *testing.T, r library.Store, threadID string, want int) {
	t.Helper()
	rows, err := r.LibraryPage(ctx, owner, library.PageQuery{Limit: 10})
	must(t, err)
	for _, x := range rows {
		if x.ID == threadID {
			if x.QuestionPosts != want {
				t.Fatalf("thread %s counts %d question posts, want %d", threadID, x.QuestionPosts, want)
			}
			return
		}
	}
	t.Fatalf("thread %s is not in the library", threadID)
}

// wantCounts checks a thread's counts in its row and in every list.
func wantCounts(t *testing.T, r library.Store, threadID string, posts, open int) {
	t.Helper()
	row, err := r.GetThreadRow(ctx, owner, threadID)
	must(t, err)
	rows := []library.ThreadRow{*row}
	for _, archived := range []bool{false, true} {
		list, err := r.ListThreads(ctx, owner, archived, 10)
		must(t, err)
		rows = append(rows, list...)
	}
	viewer := row.Artifact()
	forAgent, err := r.Continuable(ctx, permissiondomain.Viewer{Owner: owner, MachineID: viewer.MachineID, SessionID: viewer.SessionID}, 10)
	must(t, err)
	seen := 0
	for _, x := range append(rows, forAgent...) {
		if x.ID != threadID {
			continue
		}
		seen++
		if x.Posts != posts || x.OpenQuestions != open {
			t.Fatalf("thread %s shows %d posts, %d open questions; want %d, %d", threadID, x.Posts, x.OpenQuestions, posts, open)
		}
	}
	if seen != 4 {
		t.Fatalf("thread %s is in %d of the row and 3 lists", threadID, seen)
	}
}
