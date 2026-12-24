package sqlite

// This file is the source of postgres/copypurge.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (r *repo) RemovedCopies(ctx context.Context, before time.Time, after sharing.RemovedCopy, limit int) ([]sharing.RemovedCopy, error) {
	rows, err := r.q.RemovedCopies(ctx, db.RemovedCopiesParams{Before: ms(before), AfterRemovedAt: ms(after.RemovedAt), AfterID: after.ID,
		MaxRows: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list removed copies")
	}
	out := make([]sharing.RemovedCopy, 0, len(rows))
	for _, c := range rows {
		out = append(out, sharing.RemovedCopy{ID: c.ID, Owner: kernel.OwnerID(c.OwnerID), RemovedAt: tm(c.RemovedAt)})
	}
	return out, nil
}

// CopyFiles reads the content as text, as the search for a file's uses does,
// so it finds all the copy holds, also in content that is no valid JSON.
func (r *repo) CopyFiles(ctx context.Context, id string) ([]string, error) {
	c, err := r.q.GetCopy(ctx, id)
	return sqlstore.NamedFiles(c.Content), notFound(err, "copy")
}

// SearchContent looks for the files in all the owner has.
func (r *repo) SearchContent(ctx context.Context, owner kernel.OwnerID, sha256s []string) (library.ContentFiles, error) {
	return sqlstore.FilesInContent(ctx, r.read, dialect, owner, sha256s)
}

// PurgeCopy empties the copy first, so that it doesn't count as a use of its
// own files, and claims the files last, as PurgeArtifact does.
func (r *repo) PurgeCopy(ctx context.Context, c sharing.RemovedCopy, sha256s []string, content library.ContentFiles) ([]string, error) {
	if err := r.q.EmptyCopy(ctx, c.ID); err != nil {
		return nil, wrap(err, "empty a removed copy")
	}
	held, err := sqlstore.ClaimFiles(ctx, r.tx, dialect, c.Owner, sha256s)
	if err != nil {
		return nil, err
	}
	unused, err := r.unusedFiles(ctx, c.Owner, held, content)
	if err != nil {
		return nil, err
	}
	return unused, r.forgetFiles(ctx, string(c.Owner), unused)
}
