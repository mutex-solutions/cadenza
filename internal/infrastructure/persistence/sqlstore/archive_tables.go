package sqlstore

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ArchiveTable is one table an account export carries (R75).
type ArchiveTable struct {
	Name string
	// ViaPosts: the table has no owner_id; its rows are the account's posts'.
	ViaPosts bool
	// Replace: the account has one row (a setting); an import replaces it.
	Replace bool
	// Skip are columns the export leaves out: ones the database fills itself.
	Skip []string
	// Zero are columns an import starts at 0, for triggers to count up.
	Zero []string
	// Place: a machine or agent session, exported as a name for history only.
	// An import keeps it removed (or revoked), with no key that works.
	Place string
}

// ArchiveTables are the tables an export carries, in the order an import
// writes them. A new table with an owner_id must be added here or to
// NotArchived; a test fails until it is (storetest).
var ArchiveTables = []ArchiveTable{
	{Name: "machines", Place: "removed_at"},
	{Name: "agent_sessions", Place: "revoked_at"},
	{Name: "threads", Skip: []string{"search_key"}, Zero: []string{"post_count", "open_questions"}},
	{Name: "posts"},
	{Name: "attachments", ViaPosts: true},
	{Name: "questions"},
	{Name: "replies"},
	{Name: "files"},
	{Name: "artifact_files"},
	{Name: "templates"},
	{Name: "access_levels", Replace: true},
	{Name: "artifact_access"},
	{Name: "grants"},
	{Name: "reply_grants"},
	{Name: "stars"},
	{Name: "drafts"},
	{Name: "retention_settings", Replace: true},
}

// NotArchived are the tables an export leaves out, and why.
var NotArchived = map[string]string{
	"owners":                 "a sign-in credential of this server",
	"web_sessions":           "devices sign in again (R75)",
	"devices":                "devices are not exported (R75)",
	"notifications":          "a log of what was sent to devices",
	"notify_settings":        "notification choices are made again on the new server, with its devices",
	"notified_events":        "which events already notified; the event log is not exported either",
	"pairings":               "machines pair again (R75)",
	"events":                 "the live stream's log",
	"access_requests":        "they end with the sessions that made them",
	"request_locks":          "a lock, no data",
	"mutes":                  "they name machines and sessions, which pair again",
	"file_uploads":           "which session posted a file first; sessions start again",
	"upload_grants":          "uploads in progress; the import records its files itself",
	"artifact_reads":         "which versions agents read; sessions start again",
	"session_cursors":        "agent inbox positions; sessions start again",
	"search_keys":            "the search index, rebuilt on import",
	"settings":               "the server's own settings, not an account's",
	"accounts":               "the account is made by signing up on the new server",
	"invites":                "the server's invitations",
	"invite_stops":           "the server's invitations",
	"quotas":                 "limits are the new server's",
	"reports":                "the server's takedown reports",
	"account_reports":        "the server's abuse reports",
	"terms_acceptances":      "terms are accepted again on the new server",
	"trusted_devices":        "devices are approved again on the new server (R75)",
	"device_requests":        "device approvals in progress",
	"admin_log":              "the server's admin log",
	"schema_migrations":      "the database's own",
	"deleted_artifacts":      "artifacts waiting out their grace period before removal",
	"pending_file_deletions": "pending garbage collection of storage objects",
	"signin_devices":         "devices sign in again (R75)",
	"refresh_tokens":         "devices sign in again (R75)",
	"passkeys":               "a passkey belongs to this server's domain; add it again",
	"recovery_codes":         "sign-in credentials of this server; make new ones",
	"signin_steps":           "sign-ins in progress",
	"email_codes":            "sign-ins in progress",
	"email_code_guards":      "sign-in limits of this server",
	"sso_identities":         "company SSO is the new server's",
	"security_log":           "this server's sign-in log",
	"signin_settings":        "the server's own settings, not an account's",
	"share_hosts":            "each holds a key for another server; add the hosts again",
	"host_keys":              "keys other servers publish here with; make new ones",
	"sent_copies":            "copies sent from this server stay where they went",
	"copies":                 "copies held here belong to their hosts and recipients",
	"copy_recipients":        "who copies here were sent to",
	"share_profiles":         "a handle is this server's; choose it again",
	"share_contacts":         "people on this server",
	"share_blocks":           "people on this server",
	"share_invites":          "the server's invitations",
	"publish_requests":       "agents' requests end with their sessions",
}

// Column is a table column and whether it holds a boolean.
type Column struct {
	Name string
	Bool bool
}

// Columns lists a table's columns in order.
func Columns(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, d Dialect, table string) ([]Column, error) {
	query := `SELECT name, type FROM pragma_table_info(?) ORDER BY cid`
	if d == Postgres {
		query = `SELECT column_name, data_type FROM information_schema.columns
WHERE table_name = $1 AND table_schema = current_schema() ORDER BY ordinal_position`
	}
	rows, err := q.QueryContext(ctx, query, table)
	if err != nil {
		return nil, kernel.Internal(err, "columns of %s", table)
	}
	defer rows.Close()
	var out []Column
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, kernel.Internal(err, "columns of %s", table)
		}
		out = append(out, Column{Name: name, Bool: strings.EqualFold(typ, "boolean")})
	}
	if err := rows.Err(); err != nil {
		return nil, kernel.Internal(err, "columns of %s", table)
	}
	return out, nil
}

// kept is cols without t's skipped ones.
func (t ArchiveTable) kept(cols []Column) []Column {
	out := cols[:0:0]
	for _, c := range cols {
		if !contains(t.Skip, c.Name) {
			out = append(out, c)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// placeholder is the n-th (from 1) argument mark.
func placeholder(d Dialect, n int) string {
	if d == Postgres {
		return "$" + strconv.Itoa(n)
	}
	return "?"
}

// Placeholders is n placeholders from the first-th on, comma-separated, for
// an IN list: "?, ?" or "$2, $3".
func Placeholders(d Dialect, first, n int) string {
	out := make([]string, n)
	for i := range out {
		out[i] = placeholder(d, first+i)
	}
	return strings.Join(out, ", ")
}
