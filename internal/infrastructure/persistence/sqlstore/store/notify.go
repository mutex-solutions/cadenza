package store

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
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

// pruneNotifications is one pass over the sends about no artifact, ranked for
// each account; sqlc can't read a DELETE that ranks.
const pruneNotifications = `DELETE FROM notifications WHERE id IN (
  SELECT r.id FROM (
    SELECT n.id, n.status, n.created_at, ROW_NUMBER() OVER (PARTITION BY n.owner_id ORDER BY n.created_at DESC, n.id DESC) AS nth
    FROM notifications n WHERE n.thread_id = '') r
  WHERE r.nth > $1 AND r.created_at < $2 AND r.status NOT IN ('held', 'summarizing', 'delivered'))`

// PruneNotifications forgets old sends about no artifact. Nothing else deletes
// them; what quiet hours still hold back stays.
func (r *repo) PruneNotifications(ctx context.Context, before time.Time, keep int) error {
	_, err := r.write.ExecContext(ctx, pruneNotifications, keep, ms(before))
	return wrap(err, "prune the delivery log")
}

// PruneDevices forgets the owner's devices turned off before the latest keep.
func (r *repo) PruneDevices(ctx context.Context, owner kernel.OwnerID, keep int) error {
	return wrap(r.q.PruneDevices(ctx, db.PruneDevicesParams{OwnerID: string(owner), Keep: int64(keep)}), "prune devices")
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

func (r *repo) DropClosedClaimed(ctx context.Context, owner kernel.OwnerID) (int, error) {
	n, err := r.q.DropClosedClaimed(ctx, string(owner))
	return int(n), wrap(err, "drop closed notifications")
}

// ClaimedAbout lists the claimed notifications that say what they are about.
func (r *repo) ClaimedAbout(ctx context.Context, owner kernel.OwnerID) ([]notifydomain.Entry, error) {
	rows, err := r.q.ClaimedAbout(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list claimed notifications")
	}
	out := make([]notifydomain.Entry, 0, len(rows))
	for _, row := range rows {
		parts := strings.SplitN(row.ID, ":", 4)
		if len(parts) != 4 {
			continue
		}
		out = append(out, notifydomain.Entry{ID: row.ID, Owner: owner, ThreadID: row.ThreadID, Status: notifydomain.StatusSummarizing,
			About: notifydomain.About{Kind: parts[1], SessionID: parts[2], RefID: parts[3]}})
	}
	return out, nil
}

// DropClaimed deletes a claimed notification that ClaimedAbout listed; false
// when it isn't claimed any more.
func (r *repo) DropClaimed(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	n, err := r.q.DropClaimed(ctx, db.DropClaimedParams{OwnerID: string(owner), ID: id})
	return n > 0, wrap(err, "drop a settled notification")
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

func (r *repo) AnsweredSincePost(ctx context.Context, owner kernel.OwnerID, threadID string, postSeq int64) (bool, error) {
	n, err := r.q.AnsweredSincePost(ctx, db.AnsweredSincePostParams{ThreadID: threadID, Recipient: string(owner), PostSeq: postSeq})
	return n != 0, wrap(err, "check answers before a post")
}

func (r *repo) EndQuestionRetries(ctx context.Context, before time.Time) error {
	return wrap(r.q.EndQuestionRetries(ctx, ms(before)), "end old question retries")
}

func (r *repo) PendingQuestionRetries(ctx context.Context, before time.Time, perOwner int) ([]notifydomain.Entry, error) {
	rows, err := r.q.PendingQuestionRetries(ctx, db.PendingQuestionRetriesParams{Before: ms(before), PerOwner: int64(perOwner)})
	if err != nil {
		return nil, wrap(err, "list failed questions")
	}
	out := make([]notifydomain.Entry, 0, len(rows))
	for _, row := range rows {
		_, suffix, _ := strings.Cut(row.ID, ":")
		count, question, _ := strings.Cut(suffix, ":")
		attempt, err := strconv.Atoi(count)
		if err != nil {
			return nil, wrap(err, "read question attempt")
		}
		out = append(out, notifydomain.Entry{ID: row.ID, Owner: kernel.OwnerID(row.OwnerID), DeviceID: row.DeviceID, ThreadID: row.ThreadID, CreatedAt: tm(row.CreatedAt), DueAt: tmOrZero(row.DueAt), QuestionID: question, Attempt: attempt})
	}
	return out, nil
}

func (r *repo) TakeQuestionRetry(ctx context.Context, id string) (bool, error) {
	n, err := r.q.TakeQuestionRetry(ctx, id)
	return n == 1, wrap(err, "take question retry")
}

func (r *repo) CreateNotification(ctx context.Context, e *notifydomain.Entry) error {
	// Held notifications have no device. Keep the question reference in
	// that slot so even a restarted summary can check this exact question.
	device := e.DeviceID
	if e.Status == notifydomain.StatusHeld {
		device = e.QuestionID
	}
	// A failed send is its own durable retry ticket. Keep its reference
	// and retry number in a private suffix, never in the public log.
	id, status := e.ID, e.Status
	if e.Attempt > 0 && status == notifydomain.StatusFailed {
		id += ":" + strconv.Itoa(e.Attempt) + ":" + e.QuestionID
		status = "retry"
	}
	// What a held notification is about is kept the same way; its own
	// reference is last, since that may hold the separator.
	if a := e.About; a.Kind != "" && status == notifydomain.StatusHeld {
		id += ":" + a.Kind + ":" + a.SessionID + ":" + a.RefID
	}
	return wrap(r.q.CreateNotification(ctx, db.CreateNotificationParams{ID: id, OwnerID: string(e.Owner), DeviceID: device,
		Provider: e.Provider, Title: e.Title, Body: e.Body, ThreadID: e.ThreadID, Status: status, Error: e.Error,
		CreatedAt: ms(e.CreatedAt), Kind: e.Kind, DueAt: msOrZero(e.DueAt)}), "log notification")
}

func (r *repo) ListNotifications(ctx context.Context, owner kernel.OwnerID, limit int) ([]notifydomain.Entry, error) {
	ns, err := r.q.ListNotifications(ctx, db.ListNotificationsParams{OwnerID: string(owner), RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list notifications")
	}
	out := make([]notifydomain.Entry, 0, len(ns))
	for _, n := range ns {
		var question string
		n.ID, _, _ = strings.Cut(n.ID, ":")
		switch n.Status {
		case "retry":
			n.Status = notifydomain.StatusFailed
		case notifydomain.StatusHeld, notifydomain.StatusSummarizing, notifydomain.StatusDelivered, notifydomain.StatusSummarized:
			question, n.DeviceID = n.DeviceID, ""
		}
		out = append(out, notifydomain.Entry{ID: n.ID, Owner: kernel.OwnerID(n.OwnerID), DeviceID: n.DeviceID, QuestionID: question, Provider: n.Provider,
			Title: n.Title, Body: n.Body, ThreadID: n.ThreadID, Status: n.Status, Error: n.Error, CreatedAt: tm(n.CreatedAt), Kind: n.Kind})
	}
	return out, nil
}
