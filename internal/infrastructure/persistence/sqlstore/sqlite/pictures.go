package sqlite

// This file is the source of postgres/pictures.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (r *repo) KeepSharp(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	sharp, err := r.q.GetKeepSharp(ctx, string(owner))
	err = notFound(err, "picture settings")
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil // never set: pictures are made smaller
	}
	return sharp != 0, err
}

func (r *repo) SetKeepSharp(ctx context.Context, owner kernel.OwnerID, sharp bool, at time.Time) error {
	var v int64
	if sharp {
		v = 1
	}
	return wrap(r.q.SetKeepSharp(ctx, db.SetKeepSharpParams{OwnerID: string(owner), Sharp: v, UpdatedAt: ms(at)}),
		"set picture settings")
}
