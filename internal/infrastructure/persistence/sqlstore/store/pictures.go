package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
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
