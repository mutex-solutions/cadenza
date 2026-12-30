package store

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// notOver is a key that was given and isn't over: its request is open, or its
// one use began and its computer hasn't said how it ended.
const notOver = `(state <> 'closed' OR (result = 'consumed' AND EXISTS (SELECT 1 FROM key_runs u
  WHERE u.owner_id = key_requests.owner_id AND u.request_id = key_requests.id AND u.result IN ('unknown', 'running'))))`

// webSessionsEnded is signInsEnded for Local web sessions, by their hashes:
// answers and apps name the session, and approvals the devices that had it.
func (r *repo) webSessionsEnded(ctx context.Context, owner kernel.OwnerID, at time.Time, hashes []string, devices ...string) error {
	signIns := make([]string, 0, len(hashes)+len(devices))
	for _, hash := range hashes {
		signIns = append(signIns, accessdomain.ParentWebSession+hash)
	}
	for _, id := range devices {
		if id != "" { // a session from before devices were approved has none
			signIns = append(signIns, id)
		}
	}
	return r.signInsEnded(ctx, owner, at, signIns)
}

// signInsEnded is what the end of sign-ins means for keys and approvals,
// whichever way they ended in this transaction: what they gave is closed, what
// they approved and no device collected is cancelled, and so it is for the apps
// handed from them, which are signed out with them. An app can't hand its
// sign-in on, so there is nothing further down. A program that uses a key
// given once is told to stop; when that key was used up stays as it was.
//
// The caller took the account's lock first (LockOwner), as whoever gives a key,
// approves a device or collects an approval does. The number of parameters stays bounded.
func (r *repo) signInsEnded(ctx context.Context, owner kernel.OwnerID, at time.Time, signIns []string) error {
	if len(signIns) == 0 {
		return nil
	}
	if err := r.lockGiven(ctx, owner); err != nil {
		return err
	}
	for batch := range slices.Chunk(signIns, 500) {
		ids := make([]any, len(batch))
		for i, id := range batch {
			ids[i] = id
		}
		if _, err := r.write.ExecContext(ctx, CloseGivenSQL(placesFrom(3, len(ids))), append([]any{ms(at), string(owner)}, ids...)...); err != nil {
			return wrap(err, "stop what signed-out devices gave")
		}
		if _, err := r.write.ExecContext(ctx, CancelApprovedSQL(placesFrom(2, len(ids))), append([]any{string(owner)}, ids...)...); err != nil {
			return wrap(err, "cancel what signed-out devices approved")
		}
	}
	return nil
}

// placesFrom are n placeholders, the first one numbered first.
func placesFrom(first, n int) []string {
	places := make([]string, n)
	for i := range places {
		places[i] = "$" + strconv.Itoa(first+i)
	}
	return places
}

// CloseGivenSQL closes what the sign-ins at places gave, and their apps.
func CloseGivenSQL(places []string) string {
	ended := strings.Join(places, ", ")
	return `UPDATE key_requests SET closed_at = CASE WHEN state = 'closed' THEN closed_at ELSE $1 END,
  state = 'closed', result = 'stopped', sealed = NULL
WHERE owner_id = $2 AND (answered_by IN (` + ended + `) OR answered_by IN (
  SELECT id FROM signin_devices WHERE owner_id = $2 AND parent_id IN (` + ended + `))) AND ` + notOver
}

// CancelApprovedSQL cancels what the sign-ins at places approved, and their
// apps, and no device collected. In Local mode a link beside the request says
// who approved it.
func CancelApprovedSQL(places []string) string {
	ended := strings.Join(places, ", ")
	byEnded := `(approved_by IN (` + ended + `) OR approved_by IN (
  SELECT id FROM signin_devices WHERE owner_id = $1 AND parent_id IN (` + ended + `)))`
	return `UPDATE device_requests SET status = 'cancelled'
WHERE owner_id = $1 AND status = 'approved' AND (` + byEnded + ` OR device_id IN (
  SELECT device_id FROM device_requests WHERE owner_id = $1 AND status = 'linked' AND ` + byEnded + `))`
}

// LockGivenSQL is LockRequests (permission.sql) for each computer with a key
// that isn't over, in the order everybody locks several.
const LockGivenSQL = `INSERT INTO request_locks (owner_id, machine_id)
SELECT DISTINCT owner_id, machine_id FROM key_requests WHERE owner_id = $1 AND answered_by <> '' AND ` + notOver + `
ORDER BY machine_id ON CONFLICT (owner_id, machine_id) DO UPDATE SET machine_id = excluded.machine_id`

// lockGiven keeps the account's computers from starting anything until the
// transaction ends: a start before it is seen, one after it finds the key
// closed. It takes them all at once, not only those of the sign-ins at hand,
// so that a transaction that ends one after the other keeps to the order.
// SQLite runs one writer transaction at a time.
func (r *repo) lockGiven(ctx context.Context, owner kernel.OwnerID) error {
	if r.dialect == sqlstore.SQLite {
		return nil
	}
	_, err := r.write.ExecContext(ctx, LockGivenSQL, string(owner))
	return wrap(err, "lock the computers with a key")
}
