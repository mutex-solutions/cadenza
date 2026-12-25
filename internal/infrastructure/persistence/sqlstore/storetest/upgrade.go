package storetest

import (
	"database/sql"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// v01Schema is the last schema version v0.1 shipped.
const v01Schema = 2

// legacyRows are a v0.1 thread with a file attachment, a template whose data
// refers to an image and its preview, and a reply with a photo. Literal
// values keep the SQL the same on both engines.
var legacyRows = []string{
	// Text that is not JSON must not fail the upgrade.
	`INSERT INTO attachments (post_id, idx, template, version, data, view, file)
	 VALUES ('p_old', 2, 'ui-change', 1, '{not json', '{}', 'nor this')`,
	`INSERT INTO replies (id, owner_id, thread_id, post_id, question_id, session_id, kind, choice, text, verdict, spot, files,
	 extra, seq, created_at, agent_reply)
	 VALUES ('r_bad', 'o_1', 't_old', 'p_old', '', 's_old', 'note', '', '', '', '', '[{broken', '', 2, 1, '')`,
	`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, read_at)
	 VALUES ('t_old', 'o_1', 's_old', 'm_old', 'Old thread', 'active', 2, 1, 1, 0)`,
	`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
	 VALUES ('p_old', 'o_1', 't_old', 1, 'Old', '', '', 's_old', 'r_old', 1)`,
	`INSERT INTO attachments (post_id, idx, template, version, data, view, file)
	 VALUES ('p_old', 0, '', 0, '', '', '{"sha256":"` + legacyFile + `","size":3,"type":"text/html","name":"a.html"}')`,
	`INSERT INTO attachments (post_id, idx, template, version, data, view, file)
	 VALUES ('p_old', 1, 'ui-change', 1, '{"after":{"sha256":"` + legacyImage + `","preview_sha256":"` + legacyPreview +
		`"},"changes":["x"]}', '{}', '')`,
	`INSERT INTO replies (id, owner_id, thread_id, post_id, question_id, session_id, kind, choice, text, verdict, spot, files,
	 extra, seq, created_at, agent_reply)
	 VALUES ('r_old', 'o_1', 't_old', 'p_old', '', 's_old', 'note', '', '', '', '', '[{"sha256":"` + legacyPhoto + `"}]', '', 1, 1, '')`,
	// The owner's password and a browser signed in with it; both stay.
	`INSERT INTO owners (id, password_hash, created_at) VALUES ('o_1', 'argon2id$old', 1)`,
	`INSERT INTO web_sessions (token_hash, owner_id, created_at, expires_at) VALUES ('th_old', 'o_1', 1, 4102444800000)`,
}

var (
	legacyFile    = sha('1')
	legacyImage   = sha('2')
	legacyPreview = sha('3')
	legacyPhoto   = sha('4')
)

// Upgrade checks the permission migration on a database with v0.1 data:
// threads become agents' work, and every file they refer to is recorded, so
// agents keep downloading what they could read before. db is empty;
// open opens the store on it after the migration.
func Upgrade(t *testing.T, db *sql.DB, engine string, open func(t *testing.T) Store) {
	must(t, sqlstore.MigrateTo(ctx, db, engine, v01Schema))
	for _, q := range legacyRows {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("v0.1 data: %v\n%s", err, q)
		}
	}
	noticesWait(t, db, engine)
	must(t, sqlstore.Migrate(ctx, db, engine))
	s := open(t)
	upgradedAccount(t, s)
	noticeSeen(t, s)
	th, err := s.Library().GetThread(ctx, owner, "t_old")
	must(t, err)
	if th.Author != permissiondomain.AuthorAgent || th.Kind != librarydomain.KindPost || th.Unpublished {
		t.Fatalf("a v0.1 thread is an agent's published work, got %+v", th)
	}
	if r, err := s.Library().GetReply(ctx, owner, "r_old"); err != nil || r.Artifacts != nil {
		t.Fatalf("a v0.1 reply attaches no artifacts: %+v %v", r, err)
	}
	for _, h := range []string{legacyFile, legacyImage, legacyPreview, legacyPhoto} {
		ts, err := s.Library().FileThreads(ctx, owner, h, "", 100)
		must(t, err)
		if len(ts) != 1 || ts[0].ID != "t_old" {
			t.Errorf("file %s… after the upgrade belongs to %+v, want t_old", h[:4], ts)
		}
	}
	upgradedSignin(t, s)
}

// upgradedSignin checks a v0.1 owner keeps their password and stays signed in.
func upgradedSignin(t *testing.T, s Store) {
	o, err := s.Access().GetOwner(ctx)
	must(t, err)
	if o.EmailSetup {
		t.Fatal("a v0.1 owner was made with a password, not by email setup")
	}
	if o.PasswordHash != "argon2id$old" {
		t.Fatalf("the v0.1 password must stay, got %q", o.PasswordHash)
	}
	acct, err := s.Access().Account(ctx, owner)
	must(t, err)
	if acct.Role != access.AccountOwner {
		t.Fatalf("the v0.1 owner must be the owner, got %q", acct.Role)
	}
	d, err := s.Access().GetSigninDeviceByToken(ctx, "th_old")
	must(t, err)
	if d.Account != owner || d.Kind != accessdomain.DeviceBrowser || d.EndedAt != nil || d.ExpiresAt.Year() != 2100 {
		t.Fatalf("a v0.1 browser session must become a signed-in device: %+v", d)
	}
}

// upgradedAccount checks a v0.1 server keeps its owner as the first account
// and stays signed-in: Public mode.
func upgradedAccount(t *testing.T, s Store) {
	t.Helper()
	a, err := s.Account().GetAccount(ctx, owner)
	must(t, err)
	if a.Role != account.RoleOwner {
		t.Errorf("the v0.1 owner's account has role %q", a.Role)
	}
	if mode, err := s.Settings().GetSetting(ctx, "server_mode"); err != nil || mode != account.ModePublic {
		t.Errorf("an upgraded v0.1 server is in mode %q (%v), want public", mode, err)
	}
}
