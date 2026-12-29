package sqlstore

import (
	"database/sql"
	"maps"
	"testing"
)

// What two people still shared when one blocked the other from a copy, before a
// block ended it, ends with the upgrade as it does with a block, so unblocking
// opens nothing. Bao blocked Ana, Chi and Ana each other; Dan blocked nobody.
func TestEarlierBlocksEndWhatWasShared(t *testing.T) {
	eachEngine(t, "cadenza_blocks_shares_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 82); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine,
			`INSERT INTO share_blocks (owner_id, person_id, created_at) VALUES ('bao', 'ana', 100), ('chi', 'ana', 200), ('ana', 'chi', 300)`,
			`INSERT INTO threads (id, owner_id, session_id, machine_id, title, kind, status, next_seq, created_at, updated_at)
			SELECT 't_' || x.id, x.owner_id, 's_' || x.owner_id, 'm', 'T', 'post', 'open', 2, 1, 1 FROM (
			SELECT 'ana1' AS id, 'ana' AS owner_id UNION ALL SELECT 'ana2', 'ana' UNION ALL SELECT 'ana3', 'ana' UNION ALL SELECT 'ana4', 'ana'
			UNION ALL SELECT 'bao1', 'bao' UNION ALL SELECT 'bao2', 'bao' UNION ALL SELECT 'bao3', 'bao' UNION ALL SELECT 'bao4', 'bao'
			UNION ALL SELECT 'bao5', 'bao' UNION ALL SELECT 'chi1', 'chi') x`,
			`INSERT INTO share_people (owner_id, artifact_id, person_id, role, state, came_by, created_at, accepted_at) VALUES
			('ana', 't_ana1', 'bao', 'edit', 'in', 'handle', 1, 9), ('ana', 't_ana2', 'bao', 'view', 'invited', 'handle', 1, 0),
			('ana', 't_ana3', 'bao', 'view', 'declined', 'handle', 1, 8), ('ana', 't_ana4', 'bao', 'view', 'removed', 'handle', 1, 0),
			('bao', 't_bao1', 'ana', 'view', 'in', 'link', 1, 9), ('bao', 't_bao2', 'ana', 'view', 'invited', 'handle', 1, 0),
			('bao', 't_bao3', 'ana', 'view', 'declined', 'handle', 1, 8), ('bao', 't_bao4', 'ana', 'view', 'left', 'link', 1, 0),
			('ana', 't_ana1', 'chi', 'edit', 'in', 'handle', 1, 9), ('chi', 't_chi1', 'ana', 'view', 'in', 'handle', 1, 9),
			('ana', 't_ana1', 'dan', 'edit', 'in', 'handle', 1, 9), ('bao', 't_bao5', 'dan', 'edit', 'in', 'handle', 1, 9),
			('ana', 't_gone', 'bao', 'edit', 'removed', 'handle', 1, 0)`)
		reply := `INSERT INTO replies (id, owner_id, thread_id, post_id, question_id, session_id, kind, choice, text, verdict, spot, files, extra, seq, created_at, delivered_at, agent_reply, author_id)
			VALUES (?1, 'ana', 't_ana1', 'p_1', '', 's_ana', 'note', '', 'x', '', '', '', '', 1, 1, NULL, '', ?2)`
		if engine == "postgres" {
			reply = `INSERT INTO replies (id, owner_id, thread_id, post_id, question_id, session_id, kind, choice, text, verdict, spot, files, extra, seq, created_at, delivered_at, agent_reply, author_id)
			VALUES ($1, 'ana', 't_ana1', 'p_1', '', 's_ana', 'note', '', 'x', '', '', '', '', 1, 1, NULL, '', $2)`
		}
		for id, author := range map[string]string{"r_bao": "bao", "r_read": "bao", "r_dan": "dan", "r_own": ""} {
			if _, err := d.ExecContext(t.Context(), reply, id, author); err != nil {
				t.Fatal(err)
			}
		}
		exec(t, d, engine, `UPDATE replies SET delivered_at = 5 WHERE id = 'r_read'`,
			`INSERT INTO access_requests (id, owner_id, artifact_id, session_id, machine_id, reason, status, created_at, expires_at) VALUES
			('ar_bao', 'bao', 't_ana1', 's_1', 'm', '', 'open', 1, 99), ('ar_dan', 'dan', 't_ana1', 's_2', 'm', '', 'open', 1, 99), ('ar_own', 'bao', 't_bao1', 's_1', 'm', '', 'open', 1, 99)`,
			`INSERT INTO grants (id, owner_id, artifact_id, scope, subject_id, origin, request_id, created_at) VALUES
			('g_bao', 'ana', 't_x', 'session', '1', 'reply', '', 1), ('g_both', 'ana', 't_x', 'session', '2', 'reply', '', 1), ('g_own', 'ana', 't_x', 'session', '3', 'owner', '', 1)`,
			`INSERT INTO reply_grants (owner_id, reply_id, grant_id) VALUES ('ana', 'r_bao', 'g_bao'), ('ana', 'r_bao', 'g_both'), ('ana', 'r_dan', 'g_both')`)
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		for what, c := range map[string]struct {
			query string
			want  map[string]string
		}{
			"the shares": {`SELECT artifact_id || ' ' || person_id, state || ' ' || accepted_at FROM share_people`, map[string]string{
				"t_ana1 bao": "left 0", "t_ana2 bao": "declined 0", "t_ana3 bao": "declined 8", "t_ana4 bao": "removed 0",
				"t_bao1 ana": "removed 0", "t_bao2 ana": "removed 0", "t_bao3 ana": "removed 8", "t_bao4 ana": "removed 0",
				"t_ana1 chi": "removed 0", "t_chi1 ana": "removed 0", "t_ana1 dan": "in 9", "t_bao5 dan": "in 9", "t_gone bao": "removed 0"}},
			"the comments that wait": {`SELECT id, session_id FROM replies`, map[string]string{"r_bao": "", "r_read": "s_ana", "r_dan": "s_ana", "r_own": "s_ana"}},
			"the requests":           {`SELECT id, status FROM access_requests`, map[string]string{"ar_bao": "expired", "ar_dan": "open", "ar_own": "open"}},
			"what replies opened":    {`SELECT id, origin FROM grants`, map[string]string{"g_both": "reply", "g_own": "owner"}},
			"why it is open":         {`SELECT grant_id, reply_id FROM reply_grants`, map[string]string{"g_both": "r_dan"}},
			"the trace": {`SELECT artifact_id || ' ' || action || ' ' || subject_id, actor_kind || ' ' || actor_id || ' ' || subject_kind || ' ' || role_from || ' ' || at FROM trace`, map[string]string{
				"t_ana1 person_left bao": "person bao person edit 100", "t_bao1 person_removed ana": "person bao person view 100",
				"t_ana1 person_removed chi": "person ana person edit 300", "t_chi1 person_removed ana": "person chi person view 200",
				"t_x access_removed g_bao": "person bao grant  100"}},
			"the owners' events": {`SELECT owner_id || ' ' || thread_id || ' ' || ref_id, kind FROM events WHERE kind <> 'shared.changed'`, map[string]string{
				"ana t_ana1 bao": "sharing.changed", "bao t_bao1 ana": "sharing.changed", "ana t_ana1 chi": "sharing.changed", "chi t_chi1 ana": "sharing.changed",
				"ana t_x g_bao": "access.revoked"}},
			"the others' events": {`SELECT owner_id || ' ' || ref_id, thread_id FROM events WHERE kind = 'shared.changed'`, map[string]string{
				"bao t_ana1": "", "bao t_ana2": "", "ana t_bao1": "", "ana t_bao2": "", "ana t_bao3": "", "ana t_bao4": "", "chi t_ana1": "", "ana t_chi1": ""}},
		} {
			if got := pairs(t, d, c.query); !maps.Equal(got, c.want) {
				t.Errorf("%s: %v, want %v", what, got, c.want)
			}
		}
		var late int
		if err := d.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM events WHERE at < 1700000000000`).Scan(&late); err != nil || late != 0 {
			t.Errorf("%d events are dated before the upgrade: %v", late, err)
		}
	})
}
