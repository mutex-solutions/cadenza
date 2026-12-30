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
// answers and apps name the session, not the device that has it.
func (r *repo) webSessionsEnded(ctx context.Context, owner kernel.OwnerID, at time.Time, hashes []string) error {
	signIns := make([]string, len(hashes))
	for i, hash := range hashes {
		signIns[i] = accessdomain.ParentWebSession + hash
	}
	return r.signInsEnded(ctx, owner, at, signIns)
}

// signInsEnded is what the end of sign-ins means for keys, whichever way they
// ended in this transaction: what they gave is closed, and so is what the apps
// handed from them gave, which are signed out with them. An app can't hand its
// sign-in on, so there is nothing further down. A program that uses a key
// given once is told to stop; when that key was used up stays as it was.
//
// The caller took the account's lock first (LockOwner), as whoever gives a key
// does. The number of parameters stays bounded.
func (r *repo) signInsEnded(ctx context.Context, owner kernel.OwnerID, at time.Time, signIns []string) error {
	if len(signIns) == 0 {
		return nil
	}
	if err := r.lockGiven(ctx, owner); err != nil {
		return err
	}
	for batch := range slices.Chunk(signIns, 500) {
		places, args := make([]string, len(batch)), []any{ms(at), string(owner)}
		for i, id := range batch {
			places[i] = "$" + strconv.Itoa(i+3)
			args = append(args, id)
		}
		if _, err := r.write.ExecContext(ctx, CloseGivenSQL(places), args...); err != nil {
			return wrap(err, "stop what signed-out devices gave")
		}
	}
	return nil
}

// CloseGivenSQL closes what the sign-ins at places gave, and their apps.
func CloseGivenSQL(places []string) string {
	ended := strings.Join(places, ", ")
	return `UPDATE key_requests SET closed_at = CASE WHEN state = 'closed' THEN closed_at ELSE $1 END,
  state = 'closed', result = 'stopped', sealed = NULL
WHERE owner_id = $2 AND (answered_by IN (` + ended + `) OR answered_by IN (
  SELECT id FROM signin_devices WHERE owner_id = $2 AND parent_id IN (` + ended + `))) AND ` + notOver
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
