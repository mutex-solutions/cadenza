// Rows of deleted accounts that a change on its way stored after the deletion.

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// LeftBehindLimits keep a run small, so that others can write in between.
type LeftBehindLimits struct {
	// Lines of the admin log are what one run looks through.
	Lines int
	// Rows, settings among them, are what one transaction deletes.
	Rows int
	// Steps are the transactions one run makes at the most, and the pages of
	// Rows settings and of Rows cursors it reads.
	Steps int
}

// LeftBehind deletes what is stored under accounts that were deleted. The
// admin log says which those are: an id without an account may also be a new
// server's owner. Each run looks at some of them, the next one goes on there.
type LeftBehind struct {
	Limits LeftBehindLimits

	d    Dialect
	read Querier
	inTx func(context.Context, func(Execer) error) error

	mu     sync.Mutex
	line   logLine  // the last line of the log that is done with
	key    string   // the last setting that is done with
	cursor string   // the session whose cursor was looked at last
	turn   int      // which part goes first in this run
	tables []string // see lookIn
}

// logLine is a place in the admin log.
type logLine struct {
	at int64
	id string
}

// goneAccount is a deleted account and the first line that says so.
type goneAccount struct {
	id   string
	line logLine
}

// leftRun is what one run may still do and has done.
type leftRun struct {
	steps int
	rows  int
	files int
	kept  map[string]bool // the accounts worked through, and whether they stay
}

// LeftBehindResult counts what a run deleted.
type LeftBehindResult struct {
	// Accounts had something left and were worked through; Kept of them stay,
	// as others still use it. One with more rows than a run deletes counts in
	// the run that ends it.
	Accounts, Kept int
	// Rows were deleted, settings and cursors among them; Files of them are file records.
	// The sweep decides about the bytes.
	Rows, Files int
}

// NewLeftBehind reads through read and deletes in the transactions inTx makes.
func NewLeftBehind(d Dialect, read Querier, inTx func(context.Context, func(Execer) error) error) *LeftBehind {
	return &LeftBehind{d: d, read: read, inTx: inTx, Limits: LeftBehindLimits{Lines: 500, Rows: 500, Steps: 20}}
}

// leftThreads are the artifacts of the account; a table whose owner_id has no
// index is reached through them.
const leftThreads = "(SELECT id FROM threads WHERE owner_id = ?)"

// leftThrough is how the rows of such a table are found.
var leftThrough = map[string]string{
	"attachments":        "post_id IN (SELECT id FROM posts WHERE thread_id IN " + leftThreads + ")",
	"posts":              "thread_id IN " + leftThreads,
	"questions":          "thread_id IN " + leftThreads,
	"replies":            "thread_id IN " + leftThreads,
	"member_marks":       "artifact_id IN " + leftThreads,
	"artifact_takedowns": "artifact_id IN " + leftThreads,
	"session_cursors":    "session_id IN (SELECT id FROM agent_sessions WHERE owner_id = ? AND revoked_at IS NULL)",
	"agent_sessions":     "owner_id = ? AND revoked_at IS NULL",
}

// leftOut are the tables with an owner_id a run doesn't look in, and why.
//
//nolint:gosec // names of tables, no credentials
var leftOut = map[string]string{
	"machines":          "removed when the server starts",
	"host_keys":         "removed when the server starts",
	"share_profiles":    "handles are held after a deletion",
	"share_old_handles": "handles are held after a deletion",
	"copies":            "a removed copy is emptied by its own sweep; any other is in use",
	"copy_heads":        "they go with their copy",
	"upload_grants":     "they run out",
	"web_sessions":      "they run out, and open nothing without the account",
	"refresh_tokens":    "they run out, and open nothing without the account",
	"pairings":          "they run out",
	"device_requests":   "they run out",
	"email_codes":       "they run out",
	"signin_steps":      "they run out",
	"sso_identities":    "no content, and no index finds them",
	"artifact_reads":    "no content, and no index finds them",
}

// leftKeys are the keys of the tables SQLite keeps without a rowid.
var leftKeys = map[string]string{"catalog_uses": "(thread_id, name)"}

// lookIn lists the tables a run looks in, in the order it deletes: what is
// found through the artifacts and the sessions goes before those.
func (l *LeftBehind) lookIn(ctx context.Context) ([]string, error) {
	if l.tables != nil {
		return l.tables, nil
	}
	var out []string
	last := []string{"threads", "agent_sessions"}
	for _, table := range ownerTables() {
		if leftOut[table] != "" || slices.Contains(last, table) {
			continue
		}
		if leftThrough[table] == "" {
			cols, err := Columns(ctx, l.read, l.d, table)
			if err != nil {
				return nil, err
			}
			if !slices.ContainsFunc(cols, func(c Column) bool { return c.Name == "owner_id" }) {
				continue
			}
		}
		out = append(out, table)
	}
	l.tables = append(out, last...)
	return l.tables, nil
}

// Run looks through the next lines of the log, the next settings and the next
// cursors and deletes what it finds, all up to a limit. An account that fails
// is looked at again once the log or the settings have been gone through.
func (l *LeftBehind) Run(ctx context.Context) (LeftBehindResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	run := &leftRun{steps: l.Limits.Steps, kept: map[string]bool{}}
	// They take turns at going first, so none uses up every run's steps.
	parts := []func(context.Context, *leftRun) error{l.runRows, l.runSettings, l.runCursors}
	var errs []error
	for i := range parts {
		errs = append(errs, parts[(l.turn+i)%len(parts)](ctx, run))
	}
	l.turn = (l.turn + 1) % len(parts)
	err := errors.Join(errs...)
	res := LeftBehindResult{Accounts: len(run.kept), Rows: run.rows, Files: run.files}
	for _, kept := range run.kept {
		if kept {
			res.Kept++
		}
	}
	return res, err
}

// runRows deletes the rows of the accounts the next lines of the log name. It
// notes each account it is done with, also one that stays: the next run goes
// on behind it.
func (l *LeftBehind) runRows(ctx context.Context, run *leftRun) error {
	gone, end, err := l.deleted(ctx)
	if err != nil {
		return kernel.Internal(err, "read which accounts were deleted")
	}
	left, err := l.withRows(ctx, gone)
	if err != nil {
		return kernel.Internal(err, "look for rows of deleted accounts")
	}
	var errs []error
	for _, a := range left {
		for done := false; !done; {
			if run.steps == 0 || ctx.Err() != nil {
				return errors.Join(append(errs, ctx.Err())...)
			}
			run.steps--
			if done, err = l.step(ctx, a.id, run); err != nil {
				errs = append(errs, err)
				break
			}
		}
		l.line = a.line
	}
	l.line = end
	return errors.Join(errs...)
}

// deleted are the accounts the next lines of the log say were deleted, and
// where those lines end: at the start again after the last one.
func (l *LeftBehind) deleted(ctx context.Context) (gone []goneAccount, end logLine, err error) {
	lines := 0
	seen := map[string]bool{}
	err = eachRow(ctx, l.read, bind(l.d, `SELECT g.at, g.id, g.target,
 g.action IN ('delete', 'delete-self') AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = g.target)
 AND NOT EXISTS (SELECT 1 FROM owners o WHERE o.id = g.target)
 FROM admin_log g WHERE g.at >= ? AND (g.at > ? OR g.id > ?) ORDER BY g.at, g.id LIMIT ?`),
		[]any{l.line.at, l.line.at, l.line.id, l.Limits.Lines}, func(rows *sql.Rows) error {
			var target string
			var isGone bool
			if err := rows.Scan(&end.at, &end.id, &target, &isGone); err != nil {
				return err
			}
			if lines++; isGone && target != "" && !seen[target] {
				seen[target] = true
				gone = append(gone, goneAccount{target, end})
			}
			return nil
		})
	if lines < l.Limits.Lines {
		end = logLine{}
	}
	return gone, end, err
}

// withRows are those of the accounts that have rows left, besides settings.
func (l *LeftBehind) withRows(ctx context.Context, gone []goneAccount) ([]goneAccount, error) {
	if len(gone) == 0 {
		return nil, nil
	}
	tables, err := l.lookIn(ctx)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	ids := make([]string, len(gone))
	for i, a := range gone {
		ids[i] = a.id
	}
	in, args := inList(ids)
	for _, table := range tables {
		if where := leftThrough[table]; where != "" && table != "agent_sessions" {
			continue // the artifact or the session is found
		}
		q := "SELECT DISTINCT owner_id FROM " + table + " WHERE owner_id" + in
		if table == "agent_sessions" {
			q += " AND revoked_at IS NULL"
		}
		if err := eachRow(ctx, l.read, bind(l.d, q), args, noteIn(found)); err != nil {
			return nil, err
		}
	}
	return slices.DeleteFunc(gone, func(a goneAccount) bool { return !found[a.id] }), nil
}

// inList is " IN (…)" for some values, and the values.
func inList(values []string) (in string, args []any) {
	args = make([]any, len(values))
	for i, v := range values {
		args[i] = v
	}
	return " IN (?" + strings.Repeat(", ?", len(values)-1) + ")", args
}

// noteIn notes the one text of every row in found.
func noteIn(found map[string]bool) func(*sql.Rows) error {
	return func(rows *sql.Rows) error {
		var s string
		err := rows.Scan(&s)
		found[s] = true
		return err
	}
}

// leftThere finds which accounts are there, also the owner of a server set up
// before accounts. Each part gets the list of accounts.
var leftThere = []string{"SELECT id FROM accounts WHERE id", "SELECT id FROM owners WHERE id"}

// leftInUse finds those too, and which accounts others still use something of:
// a page, link or copy that is open, or somebody it shares an artifact with.
var leftInUse = append(slices.Clone(leftThere),
	"SELECT owner_id FROM copies WHERE removed_at IS NULL AND owner_id",
	"SELECT owner_id FROM share_links WHERE deleted_at = 0 AND off_at = 0 AND owner_id",
	"SELECT s.owner_id FROM share_people s JOIN accounts a ON a.id = s.person_id WHERE s.owner_id")

// which are the accounts any of the queries finds.
func (l *LeftBehind) which(ctx context.Context, q Querier, queries, owners []string) (map[string]bool, error) {
	found := map[string]bool{}
	if len(owners) == 0 {
		return found, nil
	}
	in, ids := inList(owners)
	var args []any
	for range queries {
		args = append(args, ids...)
	}
	err := eachRow(ctx, q, bind(l.d, strings.Join(queries, in+" UNION ")+in), args, noteIn(found))
	return found, err
}

// step deletes some rows of a deleted account in one transaction, and says
// whether nothing is left to do. It takes the locks a deletion takes, in the
// same order, and looks again under them.
func (l *LeftBehind) step(ctx context.Context, owner string, run *leftRun) (done bool, err error) {
	var used map[string]bool
	var rows int
	var files []string
	err = l.inTx(ctx, func(tx Execer) (err error) {
		if err := LockAccount(ctx, tx, l.d, kernel.OwnerID(owner)); err != nil {
			return err
		}
		if used, err = l.which(ctx, tx, leftInUse, []string{owner}); err != nil || used[owner] {
			return err
		}
		if err := lockArtifacts(ctx, tx, l.d, owner); err != nil {
			return err
		}
		if rows, files, err = l.deleteStep(ctx, tx, owner); err != nil {
			return err
		}
		return markForDeletion(ctx, tx, l.d, files)
	})
	if err != nil {
		return false, kernel.Internal(err, "delete what a deleted account left")
	}
	run.rows += rows
	run.files += len(files)
	if done = rows < l.Limits.Rows; done {
		run.kept[owner] = used[owner]
	}
	return done, nil
}

// deleteStep deletes up to Limits.Rows rows of the account.
func (l *LeftBehind) deleteStep(ctx context.Context, tx Execer, owner string) (rows int, files []string, err error) {
	for _, table := range l.tables {
		n, shas, err := l.deleteSome(ctx, tx, table, owner, l.Limits.Rows-rows)
		if err != nil {
			return 0, nil, err
		}
		files = append(files, shas...)
		if rows += n; rows == l.Limits.Rows {
			break
		}
	}
	slices.Sort(files)
	return rows, files, nil
}

// deleteSome deletes at most limit of the account's rows in table and returns
// how many, and the hashes when they are file records.
func (l *LeftBehind) deleteSome(ctx context.Context, tx Execer, table, owner string, limit int) (n int, shas []string, err error) {
	where := leftThrough[table]
	if where == "" {
		where = "owner_id = ?"
	}
	key := "ctid"
	if l.d != Postgres {
		if key = leftKeys[table]; key == "" {
			key = "rowid"
		}
	}
	q := bind(l.d, "DELETE FROM "+table+" WHERE "+key+" IN (SELECT "+strings.Trim(key, "()")+" FROM "+table+" WHERE "+where+" LIMIT ?)")
	if table == "files" {
		err := eachRow(ctx, tx, q+" RETURNING sha256", []any{owner, limit}, func(rows *sql.Rows) error {
			var sha string
			err := rows.Scan(&sha)
			shas = append(shas, sha)
			return err
		})
		return len(shas), shas, err
	}
	gone, err := tx.ExecContext(ctx, q, owner, limit)
	if err != nil {
		return 0, nil, err
	}
	deleted, err := gone.RowsAffected()
	return int(deleted), nil, err
}
