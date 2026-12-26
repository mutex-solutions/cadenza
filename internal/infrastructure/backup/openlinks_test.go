package backup_test

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// olderSchema is the schema of an earlier release, which this build migrates.
const olderSchema = 43

func change(t *testing.T, eng engine, tg backup.Target, statements ...string) {
	t.Helper()
	changeAt(t, eng, tg, olderSchema, statements...)
}

func changeAt(t *testing.T, eng engine, tg backup.Target, version int64, statements ...string) {
	t.Helper()
	name, dsn := "pgx", tg.Database
	if eng.name == "sqlite" {
		name, dsn = "sqlite", "file:"+strings.TrimPrefix(tg.Database, "sqlite:")+"?_pragma=synchronous(OFF)" // a busy disk made the migrations take minutes
	}
	db, err := sql.Open(name, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := sqlstore.MigrateTo(ctx, db, eng.name, version); err != nil {
		t.Fatal(err)
	}
	for _, q := range statements {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// olderServer is a server of an earlier release with the owner's links keep,
// gone, down, news and sent, and one link each of two members.
func olderServer(t *testing.T, eng engine) backup.Target {
	tg := eng.fresh(t)
	statements := []string{`INSERT INTO accounts (id, email, name, role, created_at) VALUES
		('o', 'o@x.test', '', 'owner', 1), ('left', 'left@x.test', '', 'member', 1), ('barred', 'barred@x.test', '', 'member', 1)`}
	for id, owner := range map[string]string{"keep": "o", "gone": "o", "down": "o", "news": "o", "sent": "o", "theirs": "left", "hidden": "barred"} {
		// A public link here is recorded as on any share host: by the host and the copy's id there.
		audience, host, remoteID, copyID := "public", "here", id, ""
		if id == "sent" {
			audience, host, remoteID, copyID = "person", "", "", id
		}
		statements = append(statements,
			fmt.Sprintf(`INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
				VALUES ('%s', '%s', 'slug-%s', '%s', '{}', '{}', '', '', 1, 1)`, id, owner, id, audience),
			fmt.Sprintf(`INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link, to_person, recipient_id,
				version, sync, sent_by, created_at, updated_at) VALUES ('s-%s', '%s', 'a', '', '%s', '%s', '%s', '%s', '', '', '', 1, 'auto', '', 1, 1)`,
				id, owner, audience, host, remoteID, copyID))
	}
	// A page on another server, which going back here never touches.
	statements = append(statements, `INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link, to_person,
		recipient_id, version, sync, sent_by, created_at, updated_at) VALUES ('s-far', 'o', 'a', '', 'public', 'far', 'elsewhere', '', '', '', '', 1, 'auto', '', 1, 1)`)
	change(t, eng, tg, statements...)
	return tg
}

// goingBack is an older server, the file saved from its newer self after
// links and accounts were closed there, and that newer self.
func goingBack(t *testing.T, eng engine) (older, newer backup.Target, saved string) {
	older, newer = olderServer(t, eng), eng.fresh(t)
	archive := filepath.Join(t.TempDir(), "before.tar.gz")
	if _, err := backup.Create(ctx, older, archive, "0.3.4"); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(ctx, newer, archive, false); err != nil {
		t.Fatal(err)
	}
	change(t, eng, newer, `UPDATE copies SET removed_at = 5 WHERE id IN ('gone', 'sent')`, `UPDATE copies SET updated_at = 5, content = '{"title":"new"}' WHERE id = 'news'`,
		`DELETE FROM copies WHERE owner_id = 'left'`, `DELETE FROM accounts WHERE id = 'left'`, `UPDATE accounts SET suspended_at = 5 WHERE id = 'barred'`,
		`INSERT INTO reports (id, reason, path, name, email, details, status, created_at) VALUES
			('r1', 'other', '/p/slug-down/files/a.png', '', '', '', 'countered', 5), ('r2', 'other', '/p/slug-keep', '', '', '', 'rejected', 5)`,
		`INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
			VALUES ('new', 'o', 'slug-new', 'public', '{}', '{}', '', '', 5, 5)`)
	saved = filepath.Join(t.TempDir(), "open.json")
	links, accounts, err := backup.SaveOpen(ctx, newer, saved, time.UnixMilli(9))
	if err != nil || links != 5 || accounts != 1 { // keep, news, new, down (only a file of it is) and the disabled account's
		t.Fatalf("saved %d links and %d accounts: %v", links, accounts, err)
	}
	return older, newer, saved
}

func listed(r backup.Reopened) string {
	ids := func(links []backup.ReopenedLink) (out []string) {
		for _, l := range links {
			out = append(out, l.ID+l.Path)
		}
		slices.Sort(out)
		return out
	}
	var accounts []string
	for _, a := range r.Accounts {
		accounts = append(accounts, a.Email)
	}
	slices.Sort(accounts)
	return fmt.Sprint(ids(r.Links), accounts, ids(r.Older))
}

const reopened = "[down/p/slug-down gone/p/slug-gone sent theirs/p/slug-theirs] [barred@x.test left@x.test] [news/p/slug-news]"

// What was removed, taken down, disabled or deleted after the backup is open
// again on the older version's database, and closes there without an upgrade.
func TestGoingBackClosesAgainWhatWasClosed(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			older, _, saved := goingBack(t, eng)
			for range 2 { // checking changes nothing
				got, err := backup.CheckOpen(ctx, older, saved)
				if err != nil || listed(got) != reopened {
					t.Fatalf("open again: %s %v\nwant        %s", listed(got), err, reopened)
				}
			}
			if got, err := backup.CloseAgain(ctx, older, saved, false, time.UnixMilli(10)); err != nil || listed(got) != reopened {
				t.Fatalf("closed %s %v", listed(got), err)
			}
			if got, err := backup.CheckOpen(ctx, older, saved); err != nil || listed(got) != "[] [] [news/p/slug-news]" {
				t.Fatalf("after closing: %s %v", listed(got), err)
			}
			if _, err := backup.CloseAgain(ctx, older, saved, true, time.UnixMilli(11)); err != nil {
				t.Fatal(err)
			}
			db := eng.raw(t, older)
			if v, err := sqlstore.SchemaVersion(ctx, db); err != nil || v != olderSchema {
				t.Fatalf("the older version's database is at schema %d now (%v)", v, err)
			}
			for query, want := range map[string]string{
				"SELECT id FROM copies WHERE removed_at IS NULL":                       "[hidden keep]",
				"SELECT id FROM sent_copies WHERE removed_at IS NULL":                  "[s-far s-hidden s-keep]",
				"SELECT id FROM sent_copies WHERE removed_at = 10 AND updated_at = 10": "[s-down s-gone s-sent s-theirs]",
			} {
				if got := tableRows(t, db, "("+query+") AS x"); fmt.Sprint(got) != want {
					t.Errorf("%s: %v, want %s", query, got, want)
				}
			}
		})
	}
}

func TestCloseAgainRefuses(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			_, newer, saved := goingBack(t, eng)
			st := eng.open(t, newer)
			release, err := st.ClaimWriter(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := backup.CloseAgain(ctx, newer, saved, false, time.UnixMilli(10)); !strings.Contains(fmt.Sprint(err), "only one may run") {
				t.Errorf("beside a running server: %v", err)
			}
			if err := release(); err != nil {
				t.Fatal(err)
			}
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			if _, _, err := backup.SaveOpen(ctx, newer, saved, time.UnixMilli(10)); err == nil {
				t.Error("an earlier file was replaced")
			}
			for name, body := range map[string]string{"empty": "", "cut": `{"open_links_format":1,"links":{"a"`, "other": `{}`} {
				file := filepath.Join(t.TempDir(), name)
				if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := backup.CloseAgain(ctx, newer, file, false, time.UnixMilli(10)); err == nil || !strings.Contains(err.Error(), "open-links save") {
					t.Errorf("%s file: %v", name, err)
				}
			}
		})
	}
}

// Whoever forgot to save first reads it from what restore --force put aside,
// also when an earlier forced restore left its own copy there.
func TestOpenLinksAreSavedFromTheDatabaseAForcedRestoreKept(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			older, newer, _ := goingBack(t, eng)
			archive := filepath.Join(t.TempDir(), "again.tar.gz")
			if _, err := backup.Create(ctx, older, archive, "0.3.4"); err != nil {
				t.Fatal(err)
			}
			late := func(want string) {
				t.Helper()
				m, err := backup.Restore(ctx, newer, archive, true)
				if err != nil {
					t.Fatal(err)
				}
				aside := newer
				if schema, ok := strings.CutPrefix(m.KeptAside, "search_path="); ok {
					u, err := url.Parse(newer.Database)
					if err != nil {
						t.Fatal(err)
					}
					q := u.Query()
					q.Set("search_path", schema)
					u.RawQuery = q.Encode()
					aside.Database = u.String()
				} else {
					aside.Database = m.KeptAside
				}
				saved := filepath.Join(t.TempDir(), "late.json")
				if _, _, err := backup.SaveOpen(ctx, aside, saved, time.UnixMilli(9)); err != nil {
					t.Fatalf("%s: %v", m.KeptAside, err)
				}
				if got, err := backup.CloseAgain(ctx, newer, saved, false, time.UnixMilli(10)); err != nil || listed(got) != want {
					t.Fatalf("from %s closed %s %v\nwant %s", m.KeptAside, listed(got), err, want)
				}
				if got, err := backup.CheckOpen(ctx, newer, saved); err != nil || !strings.HasPrefix(listed(got), "[] [] ") {
					t.Fatalf("still open: %s %v", listed(got), err)
				}
			}
			late(reopened)
			change(t, eng, newer, `UPDATE copies SET removed_at = 6 WHERE id = 'keep'`)
			late(strings.Replace(strings.Replace(reopened, "sent", "keep/p/slug-keep sent", 1), " [news/p/slug-news]", " []", 1))
		})
	}
}
