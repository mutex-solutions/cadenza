package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Two saves on different artifacts see one place left. Keep the first
// transaction open until the second either waits for it or finishes.
func TestTwoSavesShareOneMentionLimit(t *testing.T) {
	s := openEmpty(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	const owner = "o_mai"
	must(t, s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: owner, Handle: "mai", WhoCanSend: sharingdomain.SendersApprove}))
	_, err := s.p.Write.ExecContext(ctx, `INSERT INTO mention_asks
 (owner_id, artifact_id, first_place, by_kind, by_id, handle_text, excerpt, name_seq, level_at_save, created_at)
 SELECT $1,'old','p','person',$1,'ana','',1,'view',1 FROM generate_series(1,$2::int)`, owner, library.MaxMentionsWaiting-1)
	must(t, err)
	queue := func(r library.Repo, id string) error {
		n, err := r.MentionsWaiting(ctx, owner)
		if err != nil || n >= library.MaxMentionsWaiting {
			return err
		}
		return r.QueueMention(ctx, library.Mention{Owner: owner, ArtifactID: id, Place: "p", By: library.ByPerson(owner), Handle: "ana", At: time.Unix(1, 0)})
	}
	done := make(chan error, 1)
	err = s.Library().InTx(ctx, func(r library.Repo) error {
		if err := queue(r, "first"); err != nil {
			return err
		}
		go func() {
			done <- s.Library().InTx(ctx, func(other library.Repo) error { return queue(other, "second") })
			close(done)
		}()
		for {
			select {
			case err := <-done:
				return err
			default:
			}
			var waiting bool
			err := s.p.Read.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM pg_locks WHERE locktype='advisory' AND NOT granted AND database=(SELECT oid FROM pg_database WHERE datname=current_database()))`).Scan(&waiting)
			if err != nil || waiting {
				return err
			}
		}
	})
	must(t, err)
	must(t, <-done)
	n, err := s.Library().MentionsWaiting(ctx, owner)
	must(t, err)
	if n != library.MaxMentionsWaiting {
		t.Fatalf("%d waiting, want %d", n, library.MaxMentionsWaiting)
	}
}
