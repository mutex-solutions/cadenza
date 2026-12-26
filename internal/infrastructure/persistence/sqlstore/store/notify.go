package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// GetNotifySettings returns the owner's stored settings, or a NotFound error.
func (r *repo) GetNotifySettings(ctx context.Context, owner kernel.OwnerID) (json.RawMessage, error) {
	v, err := r.q.GetNotifySettings(ctx, string(owner))
	if err := notFound(err, "notification settings"); err != nil {
		return nil, err
	}
	return json.RawMessage(v), nil
}

// SaveNotifySettings stores the owner's settings.
func (r *repo) SaveNotifySettings(ctx context.Context, owner kernel.OwnerID, settings json.RawMessage, at time.Time) error {
	return wrap(r.q.SaveNotifySettings(ctx, db.SaveNotifySettingsParams{OwnerID: string(owner), Settings: string(settings),
		UpdatedAt: ms(at)}), "save notification settings")
}

// ClaimEvent records that the event is being handled; false if it already was.
func (r *repo) ClaimEvent(ctx context.Context, owner kernel.OwnerID, seq int64, at time.Time) (bool, error) {
	n, err := r.q.ClaimNotifiedEvent(ctx, db.ClaimNotifiedEventParams{OwnerID: string(owner), EventSeq: seq, CreatedAt: ms(at)})
	if err != nil {
		return false, wrap(err, "claim event")
	}
	return n == 1, nil
}

// PruneClaims forgets handled events older than before.
func (r *repo) PruneClaims(ctx context.Context, before time.Time) error {
	return wrap(r.q.PruneNotifiedEvents(ctx, ms(before)), "prune handled events")
}

// HeldOwners lists owners with notifications held back by quiet hours.
func (r *repo) HeldOwners(ctx context.Context) ([]kernel.OwnerID, error) {
	ids, err := r.q.ListHeldOwners(ctx)
	if err != nil {
		return nil, wrap(err, "list held notifications")
	}
	out := make([]kernel.OwnerID, 0, len(ids))
	for _, id := range ids {
		out = append(out, kernel.OwnerID(id))
	}
	return out, nil
}

// CountHeld is how many notifications quiet hours hold back for owner.
func (r *repo) CountHeld(ctx context.Context, owner kernel.OwnerID) (int, error) {
	n, err := r.q.CountHeldNotifications(ctx, string(owner))
	return int(n), wrap(err, "count held notifications")
}

// HeldOfOthers lists the artifacts of other people that what quiet hours hold
// back for owner is about.
func (r *repo) HeldOfOthers(ctx context.Context, owner kernel.OwnerID) ([]string, error) {
	ids, err := r.q.ListHeldOfOthers(ctx, string(owner))
	return ids, wrap(err, "list held notifications")
}

// DropHeld forgets what quiet hours hold back for owner about one artifact.
func (r *repo) DropHeld(ctx context.Context, owner kernel.OwnerID, artifactID string) error {
	return wrap(r.q.DropHeldNotifications(ctx, db.DropHeldNotificationsParams{OwnerID: string(owner), ThreadID: artifactID}), "drop held notifications")
}

// ClaimHeld moves the owner's held notifications to summarizing and returns
// how many it claimed.
func (r *repo) ClaimHeld(ctx context.Context, owner kernel.OwnerID) (int, error) {
	n, err := r.q.ClaimHeldNotifications(ctx, string(owner))
	if err != nil {
		return 0, wrap(err, "claim held notifications")
	}
	return int(n), nil
}

// DeliverHeld marks the owner's summarizing notifications delivered and
// returns how many there were.
func (r *repo) DeliverHeld(ctx context.Context, owner kernel.OwnerID) (int, error) {
	n, err := r.q.DeliverHeldNotifications(ctx, string(owner))
	if err != nil {
		return 0, wrap(err, "mark held notifications delivered")
	}
	return int(n), nil
}

// FinishHeld marks the owner's delivered notifications summarized and
// returns how many there were.
func (r *repo) FinishHeld(ctx context.Context, owner kernel.OwnerID) (int, error) {
	n, err := r.q.FinishHeldNotifications(ctx, string(owner))
	if err != nil {
		return 0, wrap(err, "finish held notifications")
	}
	return int(n), nil
}

// UnclaimHeld returns the owner's summarizing notifications to held so a
// failed summary is tried again later.
func (r *repo) UnclaimHeld(ctx context.Context, owner kernel.OwnerID) error {
	return wrap(r.q.UnclaimHeldNotifications(ctx, string(owner)), "unclaim held notifications")
}
