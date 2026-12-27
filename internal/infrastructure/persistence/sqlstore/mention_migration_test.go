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
