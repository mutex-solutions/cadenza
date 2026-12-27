package store

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (r *repo) GetPostByRetry(ctx context.Context, owner kernel.OwnerID, sessionID, retryID string, prior ...string) (*library.Post, error) {
	if len(prior) == 0 {
		p, err := r.q.GetPostByRetry(ctx, db.GetPostByRetryParams{OwnerID: string(owner), SessionID: sessionID, RetryID: retryID})
		if err := notFound(err, "post"); err != nil {
			return nil, err
		}
		return r.withAttachments(ctx, p)
	}

	// MCP has one current and up to two earlier keys. Fill unused slots
	// with the first key rather than matching an unrelated post.
	for ids := range slices.Chunk(append([]string{retryID}, prior...), 3) {
		keys := [3]string{ids[0], ids[0], ids[0]}
		copy(keys[:], ids)
		rows, err := r.q.GetPostByRetryIDs(ctx, db.GetPostByRetryIDsParams{
			OwnerID: string(owner), SessionID: sessionID, CurrentID: keys[0], PriorID: keys[1], OtherID: keys[2],
		})
		if err != nil {
			return nil, notFound(err, "post")
		}
		// More than one key can have been used. Replay in caller order,
		// not database order, and load attachments only for the winner.
		for _, id := range ids {
			for _, row := range rows {
				if row.RetryID == id {
					return r.withAttachments(ctx, row)
				}
			}
		}
	}
	return nil, kernel.NotFound("post not found")
}
