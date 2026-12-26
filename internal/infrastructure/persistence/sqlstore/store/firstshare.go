package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (r *repo) PostBefore(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) (*library.Post, error) {
	p, err := r.q.PostBefore(ctx, db.PostBeforeParams{OwnerID: string(owner), ThreadID: threadID, Before: int64(seq)})
	if err := notFound(err, "post"); err != nil {
		return nil, err
	}
	return r.withAttachments(ctx, p)
}

func (r *repo) CountVersions(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) (int, error) {
	n, err := r.q.CountVersions(ctx, db.CountVersionsParams{OwnerID: string(owner), ThreadID: threadID, Seq: int64(seq)})
	return int(n), wrap(err, "count an artifact's versions")
}

func (r *repo) ReplyBriefs(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.ReplyBrief, error) {
	rows, err := r.q.ListReplyFiles(ctx, db.ListReplyFilesParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return nil, wrap(err, "list the files of replies")
	}
	out := make([]library.ReplyBrief, 0, len(rows))
	for _, row := range rows {
		files, err := fromJSON[[]media.FileRef](row.Files)
		if err != nil {
			return nil, kernel.Internal(err, "decode files")
		}
		out = append(out, library.ReplyBrief{Kind: row.Kind, Files: files})
	}
	return out, nil
}
