package sqlstore

import (
	"context"
	"database/sql"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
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
// in tx: every row of every table with an owner_id (ArchiveTables and
// NotArchived name them all; a test keeps the lists complete), the rows that
// hang off them, rows that name it as the other party, and the account
// itself. It returns the hashes of the files the account held, so the caller
// can drop bytes nobody holds any more. Records others keep about it stay
// anonymous: a copy sent to it keeps no recipient, and the admin log and
// abuse reports keep only the id.
func DeleteAccountRows(ctx context.Context, tx *sql.Tx, d Dialect, owner kernel.OwnerID, email string) ([]string, error) {
	p := placeholder(d, 1)
	id := string(owner)
	files, err := ownerFiles(ctx, tx, p, id)
	if err != nil {
		return nil, err
	}
	// Rows that hang off the account's own rows go first.
	for _, q := range []string{
		"DELETE FROM attachments WHERE post_id IN (SELECT id FROM posts WHERE owner_id = " + p + ")",
		"DELETE FROM session_cursors WHERE session_id IN (SELECT id FROM agent_sessions WHERE owner_id = " + p + ")",
		"DELETE FROM copy_recipients WHERE copy_id IN (SELECT id FROM copies WHERE owner_id = " + p + ")",
		"UPDATE sent_copies SET recipient_id = '' WHERE recipient_id = " + p,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return nil, kernel.Internal(err, "delete account rows")
		}
	}
	for _, table := range ownerTables() {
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
	if email != "" {
		if _, err := tx.ExecContext(ctx, "DELETE FROM email_code_guards WHERE email = "+p, email); err != nil { //nolint:gosec // p is a placeholder
			return nil, kernel.Internal(err, "delete account sign-in limits")
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM accounts WHERE id = "+p, id); err != nil { //nolint:gosec // p is a placeholder
		return nil, kernel.Internal(err, "delete account")
	}
	return files, nil
}

func ownerFiles(ctx context.Context, tx *sql.Tx, p, id string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT sha256 FROM files WHERE owner_id = "+p, id) //nolint:gosec // p is a placeholder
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
