package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func toDoor(x db.Copy) sharing.Door {
	return sharing.Door{OnePerson: x.OnePerson != 0, TokenHash: x.TokenHash, Sealed: x.AddressSealed,
		UsedBy: kernel.OwnerID(x.UsedBy), UsedAt: openedAt(x.UsedAt)}
}

func (r *repo) GetCopyByToken(ctx context.Context, tokenHash string) (*sharing.Copy, error) {
	c, err := r.q.GetCopyByToken(ctx, tokenHash)
	if err := notFound(err, "copy"); err != nil {
		return nil, err
	}
	out, err := fromCopy(c)
	return &out, err
}

// createDoor stores the link of a copy that was just stored, if it has one.
func (r *repo) createDoor(ctx context.Context, c *sharing.Copy) error {
	if c.Door.TokenHash == "" {
		return nil
	}
	return wrap(r.q.SetCopyDoor(ctx, db.SetCopyDoorParams{OnePerson: flag(c.Door.OnePerson), TokenHash: c.Door.TokenHash,
		AddressSealed: c.Door.Sealed, ID: c.ID}), "store a copy's link")
}

func (r *repo) RenewDoor(ctx context.Context, c *sharing.Copy, oldHash string) error {
	n, err := r.q.RenewCopyDoor(ctx, db.RenewCopyDoorParams{TokenHash: c.Door.TokenHash, AddressSealed: c.Door.Sealed, ID: c.ID, OldHash: oldHash})
	return updated(n, err, "copy", c.ID)
}

func (r *repo) UseDoor(ctx context.Context, c *sharing.Copy, by kernel.OwnerID, at time.Time) (bool, error) {
	n, err := r.q.UseCopyDoor(ctx, db.UseCopyDoorParams{UsedBy: string(by), UsedAt: ms(at), ID: c.ID, TokenHash: c.Door.TokenHash})
	return n > 0, wrap(err, "use a link for one person")
}

func (r *repo) AcceptCopy(ctx context.Context, copyID string, person kernel.OwnerID, at time.Time) (bool, error) {
	n, err := r.q.AcceptCopy(ctx, db.AcceptCopyParams{CopyID: copyID, PersonID: string(person), AcceptedAt: ms(at)})
	return n > 0, wrap(err, "accept a copy")
}

func (r *repo) ListCopyReaders(ctx context.Context, copyID string, after sharing.ReaderCursor, limit int) ([]sharing.AcceptedBy, error) {
	rows, err := r.q.ListCopyReaders(ctx, db.ListCopyReadersParams{CopyID: copyID, AfterAt: openedMS(after.AcceptedAt), AfterID: string(after.Person),
		MaxRows: int64(limit)})
	out := make([]sharing.AcceptedBy, 0, len(rows))
	for _, x := range rows {
		out = append(out, sharing.AcceptedBy{At: tm(x.AcceptedAt),
			Person: sharingdomain.Profile{Owner: kernel.OwnerID(x.PersonID), Handle: x.Handle, Name: x.Name}})
	}
	return out, wrap(err, "list who accepted a copy")
}
