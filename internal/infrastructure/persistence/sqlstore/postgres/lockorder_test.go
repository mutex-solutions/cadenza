package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An ask that replaces a question and an answer to that question both lock
// the thread before the question; the other order (the answer reaching the
// thread through the count trigger) deadlocks.
func TestAskAndAnswerTakeLocksInTheSameOrder(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s := openForTest(t, url)
	const owner = kernel.OwnerID("o_1")
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: "s_1", MachineID: "m_1"}, "x", t0)
	q := &library.Question{ID: "q_1", Owner: owner, ThreadID: th.ID, SessionID: "s_1", Text: "?", Status: librarydomain.QuestionOpen,
		RetryID: "r1", CreatedAt: t0}
	lib := s.Library()
	must(t, lib.CreateThread(ctx, th))
	must(t, lib.CreateQuestion(ctx, q))

	askHasThread, answered := make(chan struct{}), make(chan error, 1)
	asked := make(chan error, 1)
	go func() {
		asked <- lib.InTx(ctx, func(r library.Repo) error {
			if err := r.UpdateThread(ctx, th); err != nil { // Ask touches the thread first
				return err
			}
			close(askHasThread)
			waitForLockWait(ctx, t, s) // the answer is now blocked on a lock
			replaced := *q
			if err := replaced.ReplaceWith("q_2", t0); err != nil {
				return err
			}
			return r.UpdateQuestion(ctx, &replaced)
		})
	}()
	<-askHasThread
	go func() {
		answered <- lib.InTx(ctx, func(r library.Repo) error {
			mine := *q
			if err := mine.Dismiss(t0); err != nil {
				return err
			}
			return r.UpdateQuestion(ctx, &mine)
		})
	}()
	if err := <-asked; err != nil {
		t.Fatalf("ask: %v", err)
	}
	if err := <-answered; err != nil {
		t.Fatalf("answer: %v", err)
	}
}

// Removing a CLI and every change to what it asked the owner, each paused in
// the middle of the other, both go through.
func TestRemovalAndAsksTakeLocksInTheSameOrder(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	s := openForTest(t, url)
	storetest.LockOrder(t, s, func() { waitForLockWait(context.Background(), t, s) })
}

// An owner's no and another key for the host it names wait for each other, so
// the no is never lost between them.
func TestRefusalAndAnotherHostKeyWaitForEachOther(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	s := openForTest(t, url)
	storetest.RefusalOrder(t, s, func() { waitForLockWait(context.Background(), t, s) })
}

// Two people who mark each other's artifact at the same moment lock the two
// accounts in the same order, so neither waits for the other for ever.
func TestMarksBothWaysTakeLocksInTheSameOrder(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	s := openForTest(t, url)
	storetest.StarsBothWays(t, s, func() { waitForLockWait(context.Background(), t, s) })
}

// Two replies that share a grant, taken back at the same moment: the second
// waits for the first, and the grant goes with it.
func TestRepliesTakenBackTogetherRemoveTheirGrant(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	s := openForTest(t, url)
	storetest.RepliesLeaveTogether(t, s, func() { waitForLockWait(context.Background(), t, s) })
}

// waitForLockWait waits until a session of the test database waits for a
// row lock. Postgres has no event for that, so it polls.
func waitForLockWait(ctx context.Context, t *testing.T, s *Store) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		err := s.p.Read.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n)
		if err != nil {
			t.Error(err)
			return
		}
		if n > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("no session ever waited for a lock")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Accepting a link can still need the handles lock. A profile edit takes that
// lock first, so an acceptance must not hold the mention clock until commit.
func TestMentionOrderIsAssignedAtCommit(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	s := openForTest(t, url)
	ctx := t.Context()
	tx, err := s.p.Write.BeginTx(ctx, nil)
	must(t, err)
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO share_people (owner_id, artifact_id, person_id, role, state, came_by, created_at)
 VALUES ('ana', 'plan', 'bao', 'view', 'in', 'link', 1)`)
	must(t, err)
	var before, after int64
	if err := s.p.Write.QueryRowContext(ctx, `SELECT seq FROM mention_clock WHERE id = 1 FOR UPDATE NOWAIT`).Scan(&before); err != nil {
		t.Fatalf("acceptance locked the clock before taking the handles lock: %v", err)
	}
	must(t, tx.Commit())
	must(t, s.p.Read.QueryRowContext(ctx, `SELECT mention_seq FROM share_people WHERE person_id = 'bao'`).Scan(&after))
	if after <= before {
		t.Fatalf("acceptance stamp %d was not after %d", after, before)
	}
}
