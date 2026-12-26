package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// PostsBefore bounds both the number of versions and their combined template
// data. A larger version gets a page of its own. Release the read connection
// before checking the files: opening one needs another database read.
func (r *repo) PostsBefore(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) ([]library.Post, error) {
	rows, err := r.q.PostsBefore(ctx, db.PostsBeforeParams{OwnerID: string(owner), ThreadID: threadID, Before: int64(seq), RowLimit: 32})
	if err != nil || len(rows) == 0 {
		return nil, wrap(err, "list versions before sharing")
	}
	var chars int64
	posts := make([]library.Post, 0, len(rows))
	for i, p := range rows {
		chars += p.Characters
		if i > 0 && chars > 1<<20 {
			break
		}
		posts = append(posts, library.Post{ID: p.ID, Owner: owner, ThreadID: threadID, Seq: int(p.Seq), Title: p.Title, Summary: p.Summary, Question: p.Question})
	}
	atts, err := r.q.VersionAttachments(ctx, db.VersionAttachmentsParams{OwnerID: string(owner), ThreadID: threadID, Oldest: int64(posts[len(posts)-1].Seq), Before: int64(seq)})
	if err != nil {
		return nil, wrap(err, "list attachments before sharing")
	}
	byPost, err := attachmentsByPost(atts)
	if err != nil {
		return nil, err
	}
	for i := range posts {
		posts[i].Attachments = byPost[posts[i].ID]
	}
	return posts, nil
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
