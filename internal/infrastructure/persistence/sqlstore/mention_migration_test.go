package sqlstore

import (
	"context"
	"database/sql"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
)

func TestMentionsDoNotBackfill(t *testing.T) {
	eachEngine(t, "cadenza_mention_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 70); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO share_people (owner_id,artifact_id,person_id,role,state,came_by,created_at) VALUES ('ana','plan','eve','edit','in','handle',5)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"mentions", "mention_asks", "mention_names", "mention_settings", "share_people"} {
			want := 0
			if table == "share_people" {
				want = 1
			}
			var got int
			if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&got); err != nil || got != want {
				t.Fatalf("%s: %d %v", table, got, err)
			}
		}
	})
}

func TestMentionProfileEditAfterUpgradeKeepsPendingName(t *testing.T) {
	eachEngine(t, "cadenza_mention_profile_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := t.Context()
		check := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		check(MigrateTo(ctx, d, engine, 70))
		exec(t, d, engine, `INSERT INTO share_profiles(owner_id,handle,name,email,who_can_send) VALUES ('ana','ana','','','approve'),('bao','bao','','','approve')`)
		check(Migrate(ctx, d, engine))
		q := db.New(d)
		if engine == "postgres" {
			q = db.New(mentionPostgres{d})
		}
		check(q.QueueMention(ctx, db.QueueMentionParams{OwnerID: "ana", HandleText: "bao"}))
		check(q.SaveProfile(ctx, db.SaveProfileParams{OwnerID: "bao", Handle: "bao", Name: "New display name", WhoCanSend: "approve"}))
		check(q.RecordMentionName(ctx, db.RecordMentionNameParams{OwnerID: "bao", HandleText: "bao"}))
		var changed bool
		check(d.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mention_names n WHERE n.owner_id = 'bao' AND n.seq > a.name_seq) FROM mention_asks a`).Scan(&changed))
		if changed {
			t.Fatal("same handle reported changed after upgrade")
		}
	})
}

// Migration tests run before opening a store. These three writes differ
// only in the prefix of their numbered parameters.
type mentionPostgres struct{ *sql.DB }

func (d mentionPostgres) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	b := sqlBuilder{d: Postgres}
	return d.DB.ExecContext(ctx, b.finish(query), args...)
}

func TestMentionPermissionStartsWithNextDecision(t *testing.T) {
	eachEngine(t, "mention_permission_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := t.Context()
		if err := MigrateTo(ctx, d, engine, 73); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO mentions(owner_id,artifact_id,person_id,first_place,by_kind,by_id,handle_text,excerpt,state,created_at) VALUES
 ('ana','past','alex','p','agent','a','alex','','shared',1),
 ('ana','now','mai','p','agent','a','mai','@mai','asked',1),
 ('ana','other','mai','p','agent','b','mai','@mai','asked',1),
 ('ana','member','mai','p','person','c','mai','@mai','asked',1),
 ('ana','off','chi','p','agent','a','chi','@chi','asked',1),
 ('eve','theirs','mai','p','agent','d','mai','@mai','asked',1)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		check := func(query string, want int) {
			t.Helper()
			var got int
			if err := d.QueryRowContext(ctx, query).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("%s: got %d, want %d", query, got, want)
			}
		}
		exec(t, d, engine, `UPDATE mentions SET state='shared', excerpt='' WHERE artifact_id='now'`)
		check(`SELECT COUNT(*) FROM mentions WHERE state='asked'`, 3)
		check(`SELECT COUNT(*) FROM mentions WHERE artifact_id='other' AND excerpt=''`, 1)
		const allowed = `SELECT COUNT(*) FROM mention_permissions WHERE allowed`
		check(allowed, 1)
		exec(t, d, engine, `UPDATE mentions SET state='shared' WHERE artifact_id='member'`)
		check(`SELECT COUNT(*) FROM mentions WHERE artifact_id='theirs' AND state='asked'`, 1)
		exec(t, d, engine, `INSERT INTO mention_settings(owner_id,level,updated_at) VALUES ('ana','off',2)`)
		check(allowed, 0)
		exec(t, d, engine, `UPDATE mentions SET state='shared' WHERE artifact_id='off'`)
		check(allowed, 0)
	})
}
