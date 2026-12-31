package sqlstore

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// ArchiveTable is one table an account export carries.
type ArchiveTable struct {
	Name string
	// ViaPosts: the table has no owner_id; its rows are the account's posts'.
	ViaPosts bool
	// Replace: the account has one row (a setting); an import replaces it.
	Replace bool
	// Skip are columns the export leaves out: ones the importing server fills itself,
	// or that name something only this server has.
	Skip []string
	// Zero are columns an import starts at 0, for triggers to count up.
	Zero []string
	// OwnOnly leaves out rows an invited person made (author_id): without their
	// author they could meet the owner's own.
	OwnOnly bool
	// Place: a machine or agent session, exported as a name for history only.
	// An import keeps it removed (or revoked), with no key that works.
	Place string
}

// A move carries only whether somebody else wrote this reply or version.
func (t ArchiveTable) carriesCredit() bool { return t.Name == "posts" || t.Name == "replies" }

const otherAuthor = "other_author"

// authorColumns name invited people and their agents: accounts of this server
// that the importing one doesn't have.
var authorColumns = []string{"author_id", "author_agent"}

// ArchiveTables are the tables an export carries, in the order an import
// writes them. A new table with an owner_id must be added here or to
// NotArchived; a test fails until it is (storetest).
var ArchiveTables = []ArchiveTable{
	{Name: "machines", Place: "removed_at", Skip: []string{"approved_by"}},
	{Name: "agent_sessions", Place: "revoked_at"},
	{Name: "threads", Skip: []string{"search_key", "title_words", "block_words", "agents_hidden"}, Zero: []string{"post_count", "question_posts", "open_questions"}},
	{Name: "agent_archives"},
	{Name: "posts", Skip: authorColumns},
	{Name: "attachments", ViaPosts: true},
	{Name: "questions"},
	{Name: "replies", Skip: authorColumns},
	{Name: "answer_receipts", Skip: authorColumns, OwnOnly: true},
	{Name: "files"},
	{Name: "artifact_files"},
	{Name: "templates"},
	{Name: "blocks"},
	{Name: "catalog_heads"},
	{Name: "access_levels", Replace: true},
	{Name: "artifact_access"},
	{Name: "grants"},
	{Name: "reply_grants"},
	{Name: "stars"},
	{Name: "drafts", Skip: []string{"mention_seq"}},
	{Name: "retention_settings", Replace: true},
	{Name: "picture_settings", Replace: true},
}

// NotArchived are the tables an export leaves out, and why.
var NotArchived = map[string]string{
	"owners":                 "a sign-in credential of this server",
	"web_sessions":           "devices sign in again",
	"devices":                "devices are not exported",
	"notifications":          "a log of what was sent to devices",
	"key_helpers":            "programs that use keys belong to their computers, which pair again",
	"key_removed_helpers":    "programs that use keys belong to their computers, which pair again",
	"key_runs":               "runs belong to requests signed for this server",
	"key_requests":           "requests to use a key are signed for this server",
	"notify_settings":        "notification choices are made again on the new server, with its devices",
	"notified_events":        "which events already notified; the event log is not exported either",
	"pairings":               "CLIs pair again",
	"events":                 "the live stream's log",
	"access_requests":        "they end with the sessions that made them",
	"request_locks":          "a lock, no data",
	"mutes":                  "they name machines and sessions, which pair again",
	"file_uploads":           "which session posted a file first; sessions start again",
	"upload_grants":          "uploads in progress; the import records its files itself",
	"artifact_reads":         "which versions agents read; sessions start again",
	"unsent_marks":           "they name words kept on devices, which sign in again",
	"session_cursors":        "agent inbox positions; sessions start again",
	"catalog_uses":           "found again in the content on import",
	"search_keys":            "the search index, rebuilt on import",
	"search_parts":           "the search index, rebuilt on import",
	"search_read":            "the search index, rebuilt on import",
	"settings":               "the server's own settings; what an account keeps there belongs to this server",
	"accounts":               "the account is made by signing up on the new server",
	"invites":                "the server's invitations",
	"invite_links":           "the server’s invitations",
	"invite_joins":           "the server’s invitation history",
	"invite_stops":           "the server's invitations",
	"quotas":                 "limits are the new server's",
	"reports":                "the server's takedown reports",
	"account_reports":        "the server's abuse reports",
	"terms_acceptances":      "terms are accepted again on the new server",
	"trusted_devices":        "devices are approved again on the new server",
	"device_requests":        "device approvals in progress",
	"admin_log":              "the server's admin log",
	"schema_migrations":      "the database's own",
	"deleted_artifacts":      "artifacts waiting out their grace period before removal",
	"pending_file_deletions": "pending garbage collection of storage objects",
	"signin_devices":         "devices sign in again",
	"refresh_tokens":         "devices sign in again",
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
	"sent_took_up":           "which sends made them",
	"copies":                 "copies held here belong to their hosts and recipients",
	"shared_revision":        "the current revision of this server's shared copy list",
	"copy_heads":             "what the library reads of the copies held here",
	"copy_recipients":        "who copies here were sent to",
	"shared_pages":           "public pages people here were told about",
	"share_profiles":         "a handle is this server's; choose it again",
	"share_old_handles":      "handles this server holds for a while",
	"share_contacts":         "people on this server",
	"share_blocks":           "people on this server",
	"share_invites":          "the server's invitations",
	"publish_requests":       "agents' requests end with their sessions",
	"mentions":               "decisions to share on this server",
	"mention_asks":           "names awaiting matching on this server",
	"mention_permissions":    "people allowed for mentions on this server",
	"mention_settings":       "permission to share on this server",
	"mention_names":          "order of name changes on this server",
	"mention_clock":          "order of names and acceptances on this server",
	"share_people":           "people on this server",
	"share_links":            "links of this server's address",
	"artifact_takedowns":     "this server's takedowns",
	"trace":                  "who did what; it names people of this server",
	"member_marks":           "invited people's own marks",
	"member_usage":           "limits of this server",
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
		return nil, Fault(err, "columns of %s", table)
	}
	defer rows.Close()
	var out []Column
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, Fault(err, "columns of %s", table)
		}
		out = append(out, Column{Name: name, Bool: strings.EqualFold(typ, "boolean")})
	}
	if err := rows.Err(); err != nil {
		return nil, Fault(err, "columns of %s", table)
	}
	return out, nil
}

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

// An export needs every table's columns. Read the schema in one trip, in column order.
func archiveColumns(ctx context.Context, q Querier, d Dialect) (map[string][]Column, error) {
	query := `SELECT t.name, c.name, c.type FROM sqlite_schema t JOIN pragma_table_info(t.name) c
WHERE t.type = 'table' ORDER BY t.name, c.cid`
	if d == Postgres {
		query = `SELECT table_name, column_name, data_type FROM information_schema.columns
WHERE table_schema = current_schema() ORDER BY table_name, ordinal_position`
	}
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, Fault(err, "read archive columns")
	}
	defer rows.Close()
	out := map[string][]Column{}
	for rows.Next() {
		var table, name, typ string
		if err := rows.Scan(&table, &name, &typ); err != nil {
			return nil, Fault(err, "read archive columns")
		}
		out[table] = append(out[table], Column{Name: name, Bool: strings.EqualFold(typ, "boolean")})
	}
	if err := rows.Err(); err != nil {
		return nil, Fault(err, "read archive columns")
	}
	return out, nil
}
