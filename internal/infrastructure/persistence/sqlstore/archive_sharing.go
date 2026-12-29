// The read-only part of an account export includes references, never copy contents or private profile fields.

package sqlstore

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// knownHandle is the handle that viewer may know person by, whose profile is
// joined as profile: for one who blocked them, the one from then, as in the
// query ListBlockers.
func knownHandle(viewer, person, profile string) string {
	return knownColumn("handle", viewer, person, profile)
}

// knownName is knownHandle for the name.
func knownName(viewer, person, profile string) string {
	return knownColumn("name", viewer, person, profile)
}

func knownColumn(column, viewer, person, profile string) string {
	return `COALESCE((SELECT b.` + column + ` FROM share_blocks b WHERE b.owner_id = ` + person + ` AND b.person_id = ` + viewer + `), ` +
		profile + `.` + column + `, '')`
}

// ExportSharing streams the account's sharing records without the app's list size limits.
func ExportSharing(ctx context.Context, q Querier, d Dialect, owner kernel.OwnerID, emit func(account.Row) error) error {
	person := `SELECT x.person_id, ` + knownHandle("x.owner_id", "x.person_id", "p") + ` AS handle, ` + knownName("x.owner_id", "x.person_id", "p") + ` AS name FROM `
	profile := ` x LEFT JOIN share_profiles p ON p.owner_id = x.person_id WHERE x.owner_id = `
	for _, part := range []struct{ kind, query string }{
		{"profile", `SELECT handle FROM share_profiles WHERE owner_id = `},
		{"contact", person + `share_contacts` + profile},
		{"block", person + `share_blocks` + profile},
		{"sent", `SELECT id, artifact_id, audience, version FROM sent_copies WHERE removed_at IS NULL AND owner_id = `},
		{"received", `SELECT c.id, c.owner_id AS from_id, r.state FROM copy_recipients r
			JOIN copies c ON c.id = r.copy_id JOIN accounts a ON a.id = c.owner_id
			WHERE c.removed_at IS NULL AND a.suspended_at IS NULL AND r.person_id = `},
	} {
		if err := sharingRows(ctx, q, owner, part.kind, part.query+placeholder(d, 1), emit); err != nil {
			return err
		}
	}
	return nil
}

func sharingRows(ctx context.Context, q Querier, owner kernel.OwnerID, kind, query string, emit func(account.Row) error) error {
	rows, err := q.QueryContext(ctx, query, string(owner))
	if err != nil {
		return kernel.Internal(err, "export sharing %s", kind)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return kernel.Internal(err, "export sharing %s", kind)
	}
	cols := make([]Column, len(names))
	for i, name := range names {
		cols[i].Name = name
	}
	for rows.Next() {
		r, err := scanRow(rows, cols)
		if err != nil {
			return kernel.Internal(err, "export sharing %s", kind)
		}
		if kind == "received" {
			state, _ := r["state"].(string)
			recipient := sharingdomain.Recipient{State: state}
			if !recipient.Visible() {
				continue
			}
		}
		r["kind"] = kind
		if err := emit(r); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return kernel.Internal(err, "export sharing %s", kind)
	}
	return nil
}
