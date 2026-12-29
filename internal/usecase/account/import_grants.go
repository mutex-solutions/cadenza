package account

import "github.com/mutex-solutions/cadenza/internal/kernel"

// renameGrants gives imported grants new ids: a deleted artifact keeps the ids
// of its grants until it is removed for good, and needs them when it is
// brought back. Only reply_grants names a grant.
func renameGrants(tables []Table) {
	ids := map[string]string{}
	for _, r := range rowsOf(tables, "grants") {
		id := kernel.NewID("g")
		if old, _ := r["id"].(string); old != "" {
			ids[old] = id
		}
		r["id"] = id
	}
	for _, r := range rowsOf(tables, "reply_grants") {
		if old, _ := r["grant_id"].(string); old != "" {
			r["grant_id"] = ids[old]
		}
	}
}
