package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// otherParty are the rows that name an account as the other side, not as
// their owner: shares it received, contacts and blocks that name it, grants
// and mutes about it, its pending requests and invitations, its accepted
// terms and its address's sign-in limits. Each is "table.column".
var otherParty = []string{
	"copy_recipients.person_id",
	"shared_pages.person_id",
	"shared_pages.from_id",
	"share_people.person_id",
	"mentions.person_id",
	"mention_permissions.person_id",
	"mention_asks.by_id",
	"mentions.by_id",
	"member_marks.person_id",
	"member_usage.person_id",
	"share_contacts.person_id",
	"share_blocks.person_id",
	"grants.subject_id",
	"mutes.subject_id",
	"share_invites.sender_id",
	"publish_requests.to_person",
	"terms_acceptances.subject",
}

// DeletionDeps ties the account's pending requests, events and handle reservations to the deletion.
type DeletionDeps struct {
	Requests library.MemberRequests
	Batch    *eventlog.Batch
	Vault    *Vault
}

// DeleteAccountRows removes everything account owner keeps in the database,
// in tx, and returns the hashes of the files it held so the caller can drop
// bytes nobody holds any more. Records others keep about it stay anonymous:
// a copy sent to it keeps no recipient, and the admin log and abuse reports
// keep only the id.
func DeleteAccountRows(ctx context.Context, tx *sql.Tx, d Dialect, del account.Deletion, deps DeletionDeps) ([]string, error) {
	p := placeholder(d, 1)
	id := string(del.Owner)
	// The account's lock before every other: what it is storing in somebody
	// else's artifact right now is stored before, and goes too.
	// Who deletes it is locked with it, so they are still an admin when it goes.
	if err := LockAccounts(ctx, tx, d, del.Owner, del.Actor); err != nil {
		return nil, err
	}
	if err := checkDeletion(ctx, tx, p, del); err != nil {
		return nil, err
	}
	// Then the machines' request locks, in the order minting a session
	// key takes them before the session's row, so the two can't deadlock.
	if _, err := tx.ExecContext(ctx, "DELETE FROM request_locks WHERE owner_id = "+p, id); err != nil { //nolint:gosec // p is a placeholder
		return nil, Fault(err, "delete account rows")
	}
	if err := lockArtifacts(ctx, tx, d, id); err != nil {
		return nil, err
	}
	if err := endMemberRequests(ctx, tx, p, del, deps.Requests, deps.Batch); err != nil {
		return nil, err
	}
	// Rows that hang off the account's own rows go first.
	for _, q := range []string{
		"DELETE FROM attachments WHERE post_id IN (SELECT id FROM posts WHERE owner_id = " + p + ")",
		"DELETE FROM session_cursors WHERE session_id IN (SELECT id FROM agent_sessions WHERE owner_id = " + p + ")",
		"DELETE FROM copy_recipients WHERE copy_id IN (SELECT id FROM copies WHERE owner_id = " + p + ")",
		// Who sent it something by handle keeps the copy, not the handle; an
		// address is what they typed themselves.
		"UPDATE sent_copies SET recipient_id = '', to_person = CASE WHEN to_person LIKE '@%' OR to_person NOT LIKE '%@%' THEN '' ELSE to_person END WHERE recipient_id = " + p,
		// A link for one person that it used stays used, to a copy and to an artifact.
		"UPDATE copies SET used_by = '' WHERE used_by = " + p,
		"UPDATE share_links SET used_by = '' WHERE used_by = " + p,
		// What only it attached on other people's artifacts closes to their agents.
		"DELETE FROM grants WHERE id IN (SELECT g.grant_id FROM reply_grants g JOIN replies r ON r.owner_id = g.owner_id AND r.id = g.reply_id" +
			" GROUP BY g.grant_id HAVING COUNT(*) = SUM(CASE WHEN r.author_id = " + p + " THEN 1 ELSE 0 END))",
		"DELETE FROM reply_grants WHERE reply_id IN (SELECT id FROM replies WHERE author_id = " + p + ")",
		// Reports it was handling go back to the other admins.
		"UPDATE account_reports SET handled_by = '' WHERE handled_by = " + p + " AND closed_at IS NULL",
		// A report it sent keeps the name it gave, not the account.
		"UPDATE account_reports SET reporter_id = '' WHERE reporter_id = " + p,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return nil, Fault(err, "delete account rows")
		}
	}
	files, err := deleteOwnerRows(ctx, tx, d, p, id)
	if err != nil {
		return nil, err
	}
	for _, tc := range otherParty {
		table, col := splitColumn(tc)
		del := "DELETE FROM " + table + " WHERE " + col + " = " + p //nolint:gosec // table and column come from the fixed list
		if _, err := tx.ExecContext(ctx, del, id); err != nil {
			return nil, Fault(err, "delete account rows in %s", table)
		}
	}
	if err := markForDeletion(ctx, tx, d, files); err != nil {
		return nil, err
	}
	if err := deleteHandles(ctx, tx, d, del, deps.Vault); err != nil {
		return nil, err
	}
	if err := finishDeletion(ctx, tx, d, del); err != nil {
		return nil, err
	}
	return files, nil
}

// The artifacts are locked against new requests. Only visit those with
// waiting members, before deleting the memberships that identify them.
func endMemberRequests(ctx context.Context, tx *sql.Tx, p string, del account.Deletion, r library.MemberRequests, batch *eventlog.Batch) error {
	var ids []string
	q := `SELECT DISTINCT p.artifact_id FROM share_people p JOIN access_requests a
 ON a.owner_id = p.person_id AND a.artifact_id = p.artifact_id
 WHERE a.status = 'open' AND p.owner_id = ` + p + ` ORDER BY p.artifact_id`
	err := eachRow(ctx, tx, q, []any{string(del.Owner)}, func(rows *sql.Rows) error {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	})
	if err != nil {
		return Fault(err, "list member requests")
	}
	for _, id := range ids {
		members := library.MemberAccess{Owner: del.Owner, ArtifactID: id}
		if err := members.EndRequests(ctx, r, batch, del.Log.At); err != nil {
			return err
		}
	}
	return nil
}

// deleteOwnerRows deletes the account's own rows, table by table, and returns
// the hashes of its files.
func deleteOwnerRows(ctx context.Context, tx *sql.Tx, d Dialect, p, id string) ([]string, error) {
	var files []string
	for _, table := range ownerTables() {
		if slices.Contains(handleTables, table) {
			continue // deleteHandles
		}
		if table == "files" {
			var err error
			if files, err = deleteFiles(ctx, tx, p, id); err != nil {
				return nil, err
			}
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
			return nil, Fault(err, "delete account rows in %s", table)
		}
	}
	return files, nil
}

// lockArtifacts locks the account's artifacts before their files, in the order
// every change to an artifact takes the two, so a reply with a photo and the
// deletion can't wait for each other. SQLite has one writer at a time.
func lockArtifacts(ctx context.Context, tx Execer, d Dialect, id string) error {
	if d != Postgres {
		return nil
	}
	_, err := tx.ExecContext(ctx, "SELECT id FROM threads WHERE owner_id = $1 ORDER BY id FOR UPDATE", id)
	if err != nil {
		return Fault(err, "lock the account's artifacts")
	}
	return nil
}

// markForDeletion notes in the deletion's transaction that the files' bytes
// may have to go, so the sweep deletes what this server doesn't get to.
func markForDeletion(ctx context.Context, tx Execer, d Dialect, files []string) error {
	q := "INSERT INTO pending_file_deletions (sha256) VALUES (" + placeholder(d, 1) + ") ON CONFLICT (sha256) DO NOTHING"
	for _, sha := range files {
		if _, err := tx.ExecContext(ctx, q, sha); err != nil {
			return Fault(err, "record a pending file deletion")
		}
	}
	return nil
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
			return Fault(err, "end the address's sign-ins")
		}
		// The stop links in emails to it go too; an address somebody typed
		// stays with them.
		q := "DELETE FROM share_invites WHERE email_only = 0 AND expires_at = created_at AND email = " + p //nolint:gosec // p is a placeholder
		if _, err := tx.ExecContext(ctx, q, del.Email); err != nil {
			return Fault(err, "delete the address's stop links")
		}
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM accounts WHERE id = "+p, id) //nolint:gosec // p is a placeholder
	if err != nil {
		return Fault(err, "delete account")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return kernel.NotFound("account %s was deleted already", id)
	}
	if err := endInvites(ctx, tx, p, del); err != nil {
		return err
	}
	l := del.Log
	//nolint:gosec // only placeholders are concatenated
	q := "INSERT INTO admin_log (id, at, actor, action, target, detail) VALUES (" + placeholder(d, 1) + ", " + placeholder(d, 2) + ", " +
		placeholder(d, 3) + ", " + placeholder(d, 4) + ", " + placeholder(d, 5) + ", " + placeholder(d, 6) + ")"
	if _, err := tx.ExecContext(ctx, q, l.ID, l.At.UnixMilli(), string(l.Actor), l.Action, l.Target, l.Detail); err != nil {
		return Fault(err, "log the deletion")
	}
	return nil
}

// checkDeletion re-reads the account and the actor inside the deletion's
// transaction: an account whose address or role changed since it was
// checked, or an actor who lost the right meanwhile, stops the deletion. So
// does a suspension for somebody deleting themselves: their content stays.
func checkDeletion(ctx context.Context, tx *sql.Tx, p string, del account.Deletion) error {
	var email, role string
	var targetSuspended sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT email, role, suspended_at FROM accounts WHERE id = "+p, string(del.Owner)).Scan(&email, &role, &targetSuspended)
	if errors.Is(err, sql.ErrNoRows) {
		return kernel.NotFound("account %s was deleted already", del.Owner)
	}
	if err != nil {
		return Fault(err, "read the account")
	}
	if email != del.Email || role != del.Role {
		return kernel.Conflict("the account changed while it was being deleted").WithFix("check it and try again")
	}
	if del.Actor == del.Owner {
		if targetSuspended.Valid {
			return kernel.Forbidden("this account is suspended").WithFix("ask the server's admins")
		}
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

// deleteFiles deletes the account's file records and returns their hashes. The
// deletion itself lists them, so a file added a moment before isn't missed.
func deleteFiles(ctx context.Context, tx *sql.Tx, p, id string) ([]string, error) {
	var out []string
	err := eachRow(ctx, tx, "DELETE FROM files WHERE owner_id = "+p+" RETURNING sha256", []any{id}, func(rows *sql.Rows) error {
		var sha string
		err := rows.Scan(&sha)
		out = append(out, sha)
		return err
	})
	if err != nil {
		return nil, Fault(err, "delete account files")
	}
	slices.Sort(out)
	return out, nil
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
	// Requests to use a key hang off the computer's program that made them.
	rest = slices.DeleteFunc(rest, func(name string) bool { return name == "key_helpers" })
	return append(append(out, rest...), "key_helpers")
}

func splitColumn(tc string) (table, col string) {
	for i := range len(tc) {
		if tc[i] == '.' {
			return tc[:i], tc[i+1:]
		}
	}
	return tc, ""
}

// endInvites ends the invites the account sent. Of each stays what the link in
// its email needs to stop invites to that address: the address and the token,
// not who sent it, when, or who joined by it. Those to the account's own
// address go. After the account, as accepting one locks them, so the two can't
// deadlock.
func endInvites(ctx context.Context, tx *sql.Tx, p string, del account.Deletion) error {
	//nolint:gosec // p is a placeholder
	q := "UPDATE invites SET id = token_hash, role = '" + account.RoleMember + "', invited_by = '', created_at = 0, expires_at = 0, accepted_by = '', closed_at = 0" +
		" WHERE invited_by = " + p
	if _, err := tx.ExecContext(ctx, q, string(del.Owner)); err != nil {
		return Fault(err, "end the account's invites")
	}
	if del.Email == "" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM invites WHERE invited_by = '' AND email = "+p, del.Email); err != nil { //nolint:gosec // p is a placeholder
		return Fault(err, "delete the stop links to the account's address")
	}
	return nil
}
