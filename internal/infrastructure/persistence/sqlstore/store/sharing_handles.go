package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// HandleInUse reports whether another account than except has handle, live
// or kept, or one that looks like it.
func (r *repo) HandleInUse(ctx context.Context, handle string, except kernel.OwnerID) (bool, error) {
	n, err := r.q.CountHandlesLike(ctx, db.CountHandlesLikeParams{HandleKey: sharingdomain.Skeleton(handle), ExceptOwner: string(except)})
	return n > 0, wrap(err, "look for a handle")
}

// FindPeople lists people with a live handle after a handle, by handle. It may
// find more than have the words: the caller looks again.
func (r *repo) FindPeople(ctx context.Context, viewer kernel.OwnerID, words []string, after string, limit int) ([]sharingdomain.Profile, error) {
	q, args := sqlstore.FindPeopleSQL(r.dialect, string(viewer), words, after, limit)
	rows, err := r.read.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, wrap(err, "find people")
	}
	defer rows.Close()
	var out []sharingdomain.Profile
	for rows.Next() {
		var p db.ShareProfile
		if err := rows.Scan(&p.OwnerID, &p.Handle, &p.Name, &p.Email, &p.WhoCanSend, &p.Kept, &p.KeptFrom, &p.Asked, &p.ChangedAt, &p.Taken); err != nil {
			return nil, wrap(err, "find people")
		}
		out = append(out, toProfile(p))
	}
	return out, wrap(rows.Err(), "find people")
}

// KnownPeople are the people with a live handle whom viewer dealt with.
func (r *repo) KnownPeople(ctx context.Context, viewer kernel.OwnerID) ([]sharingdomain.Profile, error) {
	rows, err := r.q.KnownPeople(ctx, string(viewer))
	return profilesOf(rows), wrap(err, "list known people")
}

func profilesOf(rows []db.ShareProfile) []sharingdomain.Profile {
	out := make([]sharingdomain.Profile, 0, len(rows))
	for _, p := range rows {
		out = append(out, toProfile(p))
	}
	return out
}

func toOldHandles(rows []db.ShareOldHandle) []sharingdomain.OldHandle {
	out := make([]sharingdomain.OldHandle, 0, len(rows))
	for _, o := range rows {
		out = append(out, sharingdomain.OldHandle{Owner: kernel.OwnerID(o.OwnerID), Handle: o.Handle, Why: o.Why, EndedAt: tm(o.EndedAt),
			Until: tmOrZero(o.HeldUntil)})
	}
	return out
}

// KnownOldHandles are the handles people viewer dealt with changed for
// another, the last first, with the name each person has today.
func (r *repo) KnownOldHandles(ctx context.Context, viewer kernel.OwnerID) ([]sharingdomain.OldHandle, error) {
	rows, err := r.q.KnownOldHandles(ctx, string(viewer))
	out := make([]sharingdomain.OldHandle, 0, len(rows))
	for _, o := range rows {
		out = append(out, sharingdomain.OldHandle{Owner: kernel.OwnerID(o.OwnerID), Handle: o.Handle, Why: o.Why, EndedAt: tm(o.EndedAt),
			Until: tmOrZero(o.HeldUntil), Name: o.Name})
	}
	return out, wrap(err, "list old handles")
}

// Blockers are who blocked viewer, as viewer knew them.
func (r *repo) Blockers(ctx context.Context, viewer kernel.OwnerID) (map[kernel.OwnerID]sharingdomain.Blocker, error) {
	rows, err := r.q.ListBlockers(ctx, string(viewer))
	out := make(map[kernel.OwnerID]sharingdomain.Blocker, len(rows))
	for _, x := range rows {
		out[kernel.OwnerID(x.OwnerID)] = sharingdomain.Blocker{Handle: x.Handle, Name: x.Name, At: tm(x.CreatedAt), Moved: x.HandleNow != x.Handle}
	}
	return out, wrap(err, "list who blocked")
}

// HasAccount reports whether owner's account is still there.
func (r *repo) HasAccount(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	n, err := r.q.CountAccount(ctx, string(owner))
	return n > 0, wrap(err, "look for the account")
}

// OldHandles are the handles owner had, the last first.
func (r *repo) OldHandles(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.OldHandle, error) {
	rows, err := r.q.ListOldHandles(ctx, string(owner))
	return toOldHandles(rows), wrap(err, "list old handles")
}

// OldHandlesLike are the old handles that are handle or look like it.
func (r *repo) OldHandlesLike(ctx context.Context, handle string) ([]sharingdomain.OldHandle, error) {
	hash, err := r.hashHandle(ctx, handle)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.OldHandlesByHash(ctx, hash)
	return toOldHandles(rows), wrap(err, "look for an old handle")
}

func (r *repo) AddOldHandle(ctx context.Context, o sharingdomain.OldHandle) error {
	hash, err := r.hashHandle(ctx, o.Handle)
	if err != nil {
		return err
	}
	return wrap(r.q.AddOldHandle(ctx, db.AddOldHandleParams{ID: kernel.NewID("oh"), KeyHash: hash, OwnerID: string(o.Owner), Handle: o.Handle,
		Why: o.Why, EndedAt: ms(o.EndedAt), HeldUntil: msOrZero(o.Until)}), "keep an old handle")
}

// DropOldHandle forgets that owner gave handle up.
func (r *repo) DropOldHandle(ctx context.Context, owner kernel.OwnerID, handle string) error {
	hash, err := r.hashHandle(ctx, handle)
	if err != nil {
		return err
	}
	return wrap(r.q.DropOldHandle(ctx, db.DropOldHandleParams{OwnerID: string(owner), KeyHash: hash}), "forget an old handle")
}

// PurgeOldHandles deletes the old handles that no longer matter at now.
func (r *repo) PurgeOldHandles(ctx context.Context, now time.Time) error {
	_, err := r.q.PurgeOldHandles(ctx, db.PurgeOldHandlesParams{Now: ms(now), ToldUntil: ms(now.Add(-sharingdomain.UsedBeforeFor))})
	return wrap(err, "purge old handles")
}

// Handles are the live handles by account.
func (r *repo) Handles(ctx context.Context) (map[kernel.OwnerID]string, error) {
	rows, err := r.q.LiveHandles(ctx)
	out := make(map[kernel.OwnerID]string, len(rows))
	for _, p := range rows {
		out[kernel.OwnerID(p.OwnerID)] = p.Handle
	}
	return out, wrap(err, "list handles")
}

// TakeHandle takes a live handle away for good and writes it into the
// person's security log; false when it isn't theirs now.
func (r *repo) TakeHandle(ctx context.Context, owner kernel.OwnerID, handle string, at time.Time) (bool, error) {
	if err := r.LockHandles(ctx); err != nil {
		return false, err
	}
	p, err := r.GetProfile(ctx, owner)
	if err != nil || p.Handle == "" || p.Handle != handle {
		return false, err
	}
	p.Lose()
	if err := r.SaveProfile(ctx, p); err != nil {
		return false, err
	}
	if err := r.AddOldHandle(ctx, sharingdomain.NewOldHandle(owner, handle, sharingdomain.HandleTaken, at)); err != nil {
		return false, err
	}
	return true, r.AppendSecurity(ctx, &access.SecurityEntry{ID: kernel.NewID("sl"), Account: owner, At: at, Kind: access.LogHandleRemoved, Detail: "@" + handle})
}

// hashHandle makes the server's key the first time.
func (r *repo) hashHandle(ctx context.Context, handle string) (string, error) {
	secret, err := r.GetSetting(ctx, sqlstore.HandleSecret)
	if kernel.Is(err, kernel.KindNotFound) {
		if err := r.q.SetSettingOnce(ctx, db.SetSettingOnceParams{Key: sqlstore.HandleSecret, Value: r.setting(sqlstore.HandleSecret, kernel.NewSecret(""))}); err != nil {
			return "", wrap(err, "keep the handles' key")
		}
		secret, err = r.GetSetting(ctx, sqlstore.HandleSecret)
	}
	return sqlstore.HashHandle(secret, handle), err
}
