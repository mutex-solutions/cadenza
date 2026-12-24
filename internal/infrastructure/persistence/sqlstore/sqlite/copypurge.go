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

func (r *repo) RemovedCopies(ctx context.Context, before time.Time, limit int) ([]string, error) {
	ids, err := r.q.RemovedCopies(ctx, db.RemovedCopiesParams{Before: ms(before), MaxRows: int64(limit)})
	return ids, wrap(err, "list removed copies")
}

// SearchContent looks for the files in all the owner has.
func (r *repo) SearchContent(ctx context.Context, owner kernel.OwnerID, sha256s []string) (library.ContentFiles, error) {
	return sqlstore.FilesInContent(ctx, r.read, dialect, owner, sha256s)
}

// PurgeCopy empties the copy first, so that it doesn't count as a use of its
// own files, and claims the files last, as PurgeArtifact does.
func (r *repo) PurgeCopy(ctx context.Context, c *sharing.Copy, sha256s []string, content library.ContentFiles) ([]string, error) {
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
