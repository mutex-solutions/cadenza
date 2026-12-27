package sqlstore

import (
	"context"
	"database/sql"
	"os"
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
		// Allowing one invitation remembers nobody: only the use case knows
		// what the owner was told.
		exec(t, d, engine, `UPDATE mentions SET state='shared', excerpt='' WHERE artifact_id='now'`)
		check(`SELECT COUNT(*) FROM mention_permissions`, 0)
		check(`SELECT COUNT(*) FROM mentions WHERE state='asked'`, 4)
		mentionRulesHold(t, d, engine, check)
	})
}

// mentionRulesHold checks each trigger of version 74.
func mentionRulesHold(t *testing.T, d *sql.DB, engine string, check func(query string, want int)) {
	t.Helper()
	const allowed = `SELECT COUNT(*) FROM mention_permissions WHERE owner_id='ivy' AND allowed`
	const stamped = `SELECT COUNT(*) FROM mention_permissions p JOIN mention_clock c ON c.seq = p.mention_seq WHERE p.owner_id='ivy' AND p.person_id='mai'`
	exec(t, d, engine, `INSERT INTO mention_permissions(owner_id,person_id,allowed) VALUES ('ivy','mai',TRUE)`)
	check(stamped, 1)
	exec(t, d, engine, `UPDATE mention_clock SET seq = seq + 1`)
	check(stamped, 0)
	exec(t, d, engine, `UPDATE mention_permissions SET allowed=TRUE WHERE owner_id='ivy'`)
	check(stamped, 1)
	// An address that is taken back says nothing about a name.
	exec(t, d, engine, `INSERT INTO share_people(owner_id,artifact_id,person_id,role,state,came_by,link_id,created_at) VALUES ('ivy','plan','mai','view','invited','email','sl_1',1)`)
	exec(t, d, engine, `UPDATE share_people SET state='removed' WHERE owner_id='ivy'`)
	exec(t, d, engine, `INSERT INTO sent_copies(id,owner_id,artifact_id,title,audience,host_id,remote_id,copy_id,link,to_person,recipient_id,version,sync,sent_by,created_at,updated_at)
 VALUES ('sc_ivy','ivy','plan','Plan','person','','','c_1','','mai@example.com','mai',1,'manual','',1,1)`)
	exec(t, d, engine, `UPDATE sent_copies SET removed_at=2 WHERE id='sc_ivy'`)
	check(allowed, 1)
	exec(t, d, engine, `INSERT INTO share_blocks(owner_id,person_id,created_at) VALUES ('ivy','mai',2)`)
	check(allowed, 0)
	exec(t, d, engine, `UPDATE mention_permissions SET allowed=TRUE WHERE owner_id='ivy'`)
	exec(t, d, engine, `INSERT INTO mention_settings(owner_id,level,updated_at) VALUES ('ivy','off',2)`)
	check(allowed, 0)
	exec(t, d, engine, `UPDATE mention_settings SET level='view' WHERE owner_id='ivy'`)
	exec(t, d, engine, `UPDATE mention_permissions SET allowed=TRUE WHERE owner_id='ivy'`)
	exec(t, d, engine, `UPDATE mention_settings SET level='off' WHERE owner_id='ivy'`)
	check(allowed, 0)
}

// A server that ran main before the release of version 74 has its first
// triggers. The next start makes them as they are now and keeps what the owner
// allowed; another start changes nothing.
func TestFirstMentionRulesAreRenewed(t *testing.T) {
	eachEngine(t, "mention_first_rules_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := t.Context()
		if err := MigrateTo(ctx, d, engine, mentionRules-1); err != nil {
			t.Fatal(err)
		}
		first, err := os.ReadFile("testdata/0074_first_" + engine + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, string(first))
		exec(t, d, engine, `INSERT INTO schema_migrations(version) VALUES (74)`)
		exec(t, d, engine, `INSERT INTO mention_permissions(owner_id,person_id,allowed,mention_seq) VALUES ('ana','bao',TRUE,1), ('ana','chi',FALSE,0)`)
		for range 2 {
			if err := Migrate(ctx, d, engine); err != nil {
				t.Fatal(err)
			}
		}
		check := func(query string, want int) {
			t.Helper()
			var got int
			if err := d.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
				t.Fatalf("%s: got %d, want %d (%v)", query, got, want, err)
			}
		}
		check(`SELECT COUNT(*) FROM mention_permissions WHERE owner_id='ana' AND person_id='bao' AND allowed AND mention_seq=1`, 1)
		check(`SELECT COUNT(*) FROM mention_permissions WHERE owner_id='ana' AND NOT allowed`, 1)
		mentionRulesHold(t, d, engine, check)
	})
}
