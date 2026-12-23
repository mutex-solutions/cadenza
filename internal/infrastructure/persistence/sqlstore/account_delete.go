package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// otherParty are the rows that name an account as the other side, not as
// their owner: shares it received, contacts and blocks that name it, grants
// and mutes about it, its pending requests and invitations, its accepted
// terms and its address's sign-in limits. Each is "table.column".
var otherParty = []string{
	"copy_recipients.person_id",
	"share_contacts.person_id",
	"share_blocks.person_id",
	"grants.subject_id",
	"mutes.subject_id",
	"share_invites.sender_id",
	"publish_requests.to_person",
	"terms_acceptances.subject",
}

// DeleteAccountRows removes everything account owner keeps in the database,
// in tx, and returns the hashes of the files it held so the caller can drop
// bytes nobody holds any more; they are noted as pending deletions too, for
// the sweep to retry. Records others keep about it stay anonymous: a copy
// sent to it keeps no recipient, and the admin log and abuse reports keep
// only the id.
func DeleteAccountRows(ctx context.Context, tx *sql.Tx, d Dialect, del account.Deletion) ([]string, error) {
	p := placeholder(d, 1)
	id := string(del.Owner)
	if err := checkDeletion(ctx, tx, p, del); err != nil {
		return nil, err
	}
	// Rows that hang off the account's own rows go first.
	for _, q := range []string{
		// The machines' request locks first, in the order minting a session
		// key takes them before the session's row, so the two can't deadlock.
		"DELETE FROM request_locks WHERE owner_id = " + p,
		"DELETE FROM attachments WHERE post_id IN (SELECT id FROM posts WHERE owner_id = " + p + ")",
		"DELETE FROM session_cursors WHERE session_id IN (SELECT id FROM agent_sessions WHERE owner_id = " + p + ")",
		"DELETE FROM copy_recipients WHERE copy_id IN (SELECT id FROM copies WHERE owner_id = " + p + ")",
		"UPDATE sent_copies SET recipient_id = '' WHERE recipient_id = " + p,
		// Invites it sent stop working; reports it was handling go back to the other admins.
		"DELETE FROM invites WHERE invited_by = " + p,
		"UPDATE account_reports SET handled_by = '' WHERE handled_by = " + p + " AND closed_at IS NULL",
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return nil, kernel.Internal(err, "delete account rows")
		}
	}
	for _, table := range ownerTables() {
		switch table {
		case "files": // last, in dropFileRecords
			continue
		case "upload_grants":
			// The only record of uploads in progress: they stay until they
			// expire, when the sweep deletes their bytes.
			continue
		}
		cols, err := Columns(ctx, tx, d, table)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(cols, func(c Column) bool { return c.Name == "owner_id" }) {
			continue
		}
		del := "DELETE FROM " + table + " WHERE owner_id = " + p //nolint:gosec // table comes from the fixed table lists
		if _, err := tx.ExecContext(ctx, del, id); err != nil {
			return nil, kernel.Internal(err, "delete account rows in %s", table)
		}
	}
	for _, tc := range otherParty {
		table, col := splitColumn(tc)
		del := "DELETE FROM " + table + " WHERE " + col + " = " + p //nolint:gosec // table and column come from the fixed list
		if _, err := tx.ExecContext(ctx, del, id); err != nil {
			return nil, kernel.Internal(err, "delete account rows in %s", table)
		}
	}
	files, err := dropFileRecords(ctx, tx, d, id)
	if err != nil {
		return nil, err
	}
	if err := finishDeletion(ctx, tx, d, del); err != nil {
		return nil, err
	}
	return files, nil
}

// finishDeletion deletes what the settings table keeps for the account, ends
// the address's sign-ins in progress, deletes the account row (NotFound when a racing deletion got there first) and logs the
// deletion, all in the deletion's transaction.
func finishDeletion(ctx context.Context, tx *sql.Tx, d Dialect, del account.Deletion) error {
	p := placeholder(d, 1)
	id := string(del.Owner)
	if err := deleteAccountSettings(ctx, tx, d, id); err != nil {
		return err
	}
	if del.Email != "" {
		// Sign-ins in progress for the address end. Its sign-in limits and
		// lockouts stay until they run out: deleting an account must not
		// reset them.
		if _, err := tx.ExecContext(ctx, "DELETE FROM email_codes WHERE email = "+p, del.Email); err != nil { //nolint:gosec // p is a placeholder
			return kernel.Internal(err, "end the address's sign-ins")
		}
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM accounts WHERE id = "+p, id) //nolint:gosec // p is a placeholder
	if err != nil {
		return kernel.Internal(err, "delete account")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return kernel.NotFound("account %s was deleted already", id)
	}
	l := del.Log
	//nolint:gosec // only placeholders are concatenated
	q := "INSERT INTO admin_log (id, at, actor, action, target, detail) VALUES (" + placeholder(d, 1) + ", " + placeholder(d, 2) + ", " +
		placeholder(d, 3) + ", " + placeholder(d, 4) + ", " + placeholder(d, 5) + ", " + placeholder(d, 6) + ")"
	if _, err := tx.ExecContext(ctx, q, l.ID, l.At.UnixMilli(), string(l.Actor), l.Action, l.Target, l.Detail); err != nil {
		return kernel.Internal(err, "log the deletion")
	}
	return nil
}

// checkDeletion re-reads the account and the actor inside the deletion's
// transaction: an account whose address or role changed since it was
// checked, or an actor who lost the right meanwhile, stops the deletion.
func checkDeletion(ctx context.Context, tx *sql.Tx, p string, del account.Deletion) error {
	var email, role string
	err := tx.QueryRowContext(ctx, "SELECT email, role FROM accounts WHERE id = "+p, string(del.Owner)).Scan(&email, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return kernel.NotFound("account %s was deleted already", del.Owner)
	}
	if err != nil {
		return kernel.Internal(err, "read the account")
	}
	if email != del.Email || role != del.Role {
		return kernel.Conflict("the account changed while it was being deleted").WithFix("check it and try again")
	}
	if del.Actor == del.Owner {
		return nil
	}
	var actorRole string
	var suspended sql.NullInt64
	err = tx.QueryRowContext(ctx, "SELECT role, suspended_at FROM accounts WHERE id = "+p, string(del.Actor)).Scan(&actorRole, &suspended)
	if err != nil || suspended.Valid || !slices.Contains(del.ActorRoles, actorRole) {
		return kernel.Forbidden("you may no longer delete this account")
	}
	return nil
}

// dropFileRecords deletes the account's file records, notes their bytes as
// pending deletions and returns their hashes. It runs after everything that
// uses the files is gone and locks the records in hash order, as a purge
// does, so the two can't deadlock.
func dropFileRecords(ctx context.Context, tx *sql.Tx, d Dialect, id string) ([]string, error) {
	files, err := ownerFiles(ctx, tx, d, id)
	if err != nil {
		return nil, err
	}
	p := placeholder(d, 1)
	for _, q := range []string{
		// Written even when it is there, as AddPendingFile does.
		"INSERT INTO pending_file_deletions (sha256) SELECT sha256 FROM files WHERE owner_id = " + p +
			" ORDER BY sha256 ON CONFLICT (sha256) DO UPDATE SET sha256 = excluded.sha256",
		"DELETE FROM files WHERE owner_id = " + p,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return nil, kernel.Internal(err, "delete the account's files")
		}
	}
	return files, nil
}

func ownerFiles(ctx context.Context, tx *sql.Tx, d Dialect, id string) ([]string, error) {
	q := "SELECT sha256 FROM files WHERE owner_id = " + placeholder(d, 1) + " ORDER BY sha256" //nolint:gosec // only a placeholder is concatenated
	if d == Postgres {
		q += " FOR UPDATE"
	}
	rows, err := tx.QueryContext(ctx, q, id)
	if err != nil {
		return nil, kernel.Internal(err, "list account files")
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			return nil, kernel.Internal(err, "list account files")
		}
		out = append(out, sha)
	}
	return out, rows.Err()
}

// ownerTables are the tables an account's rows may be in, children before
// the rows they hang off (the archive's import order, reversed), then the
// rest.
func ownerTables() []string {
	var out []string
	for i := len(ArchiveTables) - 1; i >= 0; i-- {
		out = append(out, ArchiveTables[i].Name)
	}
	rest := make([]string, 0, len(NotArchived))
	for name := range NotArchived {
		rest = append(rest, name)
	}
	slices.Sort(rest)
	return append(out, rest...)
}

func splitColumn(tc string) (table, col string) {
	for i := range len(tc) {
		if tc[i] == '.' {
			return tc[:i], tc[i+1:]
		}
	}
	return tc, ""
}
