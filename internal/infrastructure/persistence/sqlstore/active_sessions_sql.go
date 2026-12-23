// Count active sessions in a union of machines and sessions without listing them.

package sqlstore

import (
	"encoding/json"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// ActiveSessionsSQL counts each matching session once, even when several grants cover it.
func ActiveSessionsSQL(d Dialect, owner string, since int64, readers permissiondomain.ReaderSet) (string, []any) {
	b := sqlBuilder{d: d}
	query := `SELECT COUNT(*) FROM agent_sessions s JOIN machines m ON m.id = s.machine_id
WHERE s.owner_id = ` + b.arg(owner) + ` AND s.last_used_at >= ` + b.arg(since) + `
AND s.revoked_at IS NULL AND m.removed_at IS NULL AND s.id <> '' AND s.machine_id <> ''`
	if !readers.All {
		var matches []string
		if len(readers.Machines) > 0 {
			// Repeat the partial index predicate inside the OR so SQLite
			// can seek both the live-machine index and the session primary key.
			matches = append(matches, "(s.revoked_at IS NULL AND s.machine_id IN ("+b.readerIDs(readers.Machines)+"))")
		}
		if len(readers.Sessions) > 0 {
			matches = append(matches, "s.id IN ("+b.readerIDs(readers.Sessions)+")")
		}
		if len(matches) == 0 {
			return "SELECT 0", nil
		}
		query += " AND (" + strings.Join(matches, " OR ") + ")"
	}
	return b.finish(query), b.args
}

// Grants have no page limit. Bind a list as one argument so even a large
// audience cannot exhaust the engine's parameters.
func (b *sqlBuilder) readerIDs(ids []string) string {
	if len(ids) == 1 {
		return b.arg(ids[0])
	}
	data, _ := json.Marshal(ids)
	if b.d == Postgres {
		return "SELECT json_array_elements_text(CAST(" + b.arg(string(data)) + " AS json))"
	}
	return "SELECT value FROM json_each(" + b.arg(string(data)) + ")"
}
