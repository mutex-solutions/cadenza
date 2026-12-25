package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Migration 42 adds who may edit and who made what. Rows from before it
// read as before: nobody edits, a request asks to read, and a version or a
// question is its artifact's own agent's.
func TestEditingMigrationKeepsOldRowsAsTheyWere(t *testing.T) {
	eachEngine(t, "cadenza_editing_migration_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 41); err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`INSERT INTO grants (id, owner_id, artifact_id, scope, subject_id, origin, request_id, created_at, reply_id)
				VALUES ('g_1', 'o_1', 't_1', 'session', 's_1', 'direct', '', 1, '')`,
			`INSERT INTO access_requests (id, owner_id, artifact_id, session_id, machine_id, reason, status, created_at, expires_at)
				VALUES ('ar_1', 'o_1', 't_1', 's_1', 'm_1', '', 'open', 1, 9)`,
			`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
				VALUES ('p_1', 'o_1', 't_1', 1, 'Plan', '', '', 's_1', 'r1', 1)`,
			`INSERT INTO questions (id, owner_id, thread_id, post_id, session_id, text, text_html, choices, waiting, notify_title, status,
				replaced_by, retry_id, created_at) VALUES ('q_1', 'o_1', 't_1', 'p_1', 's_1', 'Ok?', '', '[]', FALSE, '', 'open', '', 'q1', 1)`,
		} {
			if _, err := d.ExecContext(ctx, q); err != nil {
				t.Fatalf("%v\n%s", err, q)
			}
		}
		if err := MigrateTo(ctx, d, engine, 42); err != nil {
			t.Fatal(err)
		}
		var canEdit, postByGrant, askedByGrant bool
		var wants, byAgent, byMachine string
		var base int64
		for q, into := range map[string][]any{
			`SELECT can_edit FROM grants WHERE id = 'g_1'`:                                {&canEdit},
			`SELECT wants FROM access_requests WHERE id = 'ar_1'`:                         {&wants},
			`SELECT base_seq, by_grant, by_agent, by_machine FROM posts WHERE id = 'p_1'`: {&base, &postByGrant, &byAgent, &byMachine},
			`SELECT by_grant FROM questions WHERE id = 'q_1'`:                             {&askedByGrant},
		} {
			if err := d.QueryRowContext(ctx, q).Scan(into...); err != nil {
				t.Fatalf("%v\n%s", err, q)
			}
		}
		if canEdit || wants != "read" || base != 0 || postByGrant || byAgent != "" || byMachine != "" || askedByGrant {
			t.Fatalf("after the migration: can_edit %v, wants %q, base %d, post by grant %v (%q, %q), question by grant %v",
				canEdit, wants, base, postByGrant, byAgent, byMachine, askedByGrant)
		}
		if _, err := d.ExecContext(ctx, `UPDATE grants SET can_edit = TRUE WHERE id = 'g_1'`); err != nil {
			t.Fatal(err)
		}
	})
}
