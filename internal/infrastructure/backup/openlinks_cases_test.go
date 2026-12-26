package backup_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func takenDown(id, path string) string {
	return `INSERT INTO reports (id, reason, path, name, email, details, status, created_at) VALUES ('` + id + `', 'other', '` + path + `', '', '', '', 'disabled', 1)`
}

// What v0.3.9 added to pages; an earlier server's database has neither.
const (
	withEnds   = `ALTER TABLE copies ADD COLUMN ends_at BIGINT NOT NULL DEFAULT 0`
	withSwitch = `ALTER TABLE copies ADD COLUMN off_at BIGINT NOT NULL DEFAULT 0`
)

// What a server that saved its open links and one restored from its backup
// differ in, and what is listed then.
func TestWhatIsOpenAgain(t *testing.T) {
	for name, c := range map[string]struct {
		before []string // in both, so also in the backup
		since  []string // only on the server that saved
		after  []string // only on the restored one, since it runs again
		want   string
	}{
		"nothing happened": {before: []string{takenDown("r", "/p/slug-keep/files/a.png")}, want: "[] [] []"},
		"a removed page with a file taken down before": {
			before: []string{takenDown("r", "/p/slug-gone/files/a.png")},
			since:  []string{`UPDATE copies SET removed_at = 5 WHERE id = 'gone'`}, want: "[gone/p/slug-gone] [] []"},
		"a removed page that was taken down before": {
			before: []string{takenDown("r", "/p/slug-gone")},
			since:  []string{`UPDATE copies SET removed_at = 5 WHERE id = 'gone'`}, want: "[gone/p/slug-gone] [] []"},
		"a second file taken down": {
			before: []string{takenDown("r", "/p/slug-keep/files/a.png")},
			since:  []string{takenDown("r2", "/p/slug-keep/files/b.png")}, want: "[keep/p/slug-keep] [] []"},
		"a report on an address that shows nothing": {since: []string{takenDown("r", "/s/slug-keep")}, want: "[] [] []"},
		"another text in the same millisecond": {
			since: []string{`UPDATE copies SET content = '{"title":"without the name"}' WHERE id = 'news'`}, want: "[] [] [news/p/slug-news]"},
		"another text by a clock that was set back": {
			since: []string{`UPDATE copies SET content = '{"title":"without the name"}', updated_at = 0 WHERE id = 'news'`}, want: "[] [] [news/p/slug-news]"},
		"a page switched off since": {
			since: []string{withEnds, withSwitch, `UPDATE copies SET off_at = 5 WHERE id = 'keep'`}, want: "[keep/p/slug-keep] [] []"},
		"a page that ended since": {
			since: []string{withEnds, withSwitch, `UPDATE copies SET ends_at = 5 WHERE id = 'keep'`}, want: "[keep/p/slug-keep] [] []"},
		"a page that is to end later": {
			since: []string{withEnds, withSwitch, `UPDATE copies SET ends_at = 50 WHERE id = 'keep'`}, want: "[] [] [keep/p/slug-keep]"},
		"a page that got a new address": {
			since: []string{`UPDATE copies SET slug = 'slug-moved' WHERE id = 'keep'`}, want: "[keep/p/slug-keep] [] []"},
		"a page that was off or ended before": {
			before: []string{withEnds, withSwitch, `UPDATE copies SET off_at = 3 WHERE id = 'keep'`, `UPDATE copies SET ends_at = 3 WHERE id = 'news'`}, want: "[] [] []"},
		"the same text at another time": {since: []string{`UPDATE copies SET updated_at = 5 WHERE id = 'news'`}, want: "[] [] []"},
		"made or changed since it runs again": {
			after: []string{`INSERT INTO accounts (id, email, name, role, created_at) VALUES ('since', 'since@x.test', '', 'member', 20)`,
				`INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
					VALUES ('since', 'o', 'slug-since', 'public', '{}', '{}', '', '', 20, 20)`,
				`UPDATE copies SET content = '{"title":"newest"}', updated_at = 20 WHERE id = 'news'`}, want: "[] [] []"},
	} {
		for _, eng := range engines() {
			t.Run(name+"/"+eng.name, func(t *testing.T) {
				t.Parallel()
				newer, restored := olderServer(t, eng), olderServer(t, eng)
				change(t, eng, newer, append(c.before, c.since...)...)
				change(t, eng, restored, append(c.before, c.after...)...)
				saved := filepath.Join(t.TempDir(), "open.json")
				if _, _, err := backup.SaveOpen(ctx, newer, saved, time.UnixMilli(9)); err != nil {
					t.Fatal(err)
				}
				got, err := backup.CloseAgain(ctx, restored, saved, true, time.UnixMilli(30))
				if err != nil || listed(got) != c.want {
					t.Fatalf("closed %s %v\nwant   %s", listed(got), err, c.want)
				}
				if got, err := backup.CheckOpen(ctx, restored, saved); err != nil || listed(got) != "[] [] []" {
					t.Fatalf("still open: %s %v", listed(got), err)
				}
			})
		}
	}
}

// Every server's owner has the same id, so a file is matched to its server by
// more than that: the wrong one would close everything.
func TestAnotherServersFileClosesNothing(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			setUp := func(at int64) backup.Target {
				tg := eng.fresh(t)
				st := eng.open(t, tg)
				defer st.Close()
				if err := access.NewService(st.Access(), kernel.NewFakeClock(time.UnixMilli(at)), eventlog.NewBus(0)).Setup(ctx, "correct horse battery"); err != nil {
					t.Fatal(err)
				}
				return tg
			}
			one, two := setUp(1000), setUp(2000)
			saved := filepath.Join(t.TempDir(), "open.json")
			if _, _, err := backup.SaveOpen(ctx, one, saved, time.UnixMilli(3000)); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.CloseAgain(ctx, two, saved, false, time.UnixMilli(3000)); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "another server") {
				t.Errorf("another server's file: %v", err)
			}
			if _, err := backup.CloseAgain(ctx, one, saved, false, time.UnixMilli(3000)); err != nil {
				t.Errorf("its own file: %v", err)
			}
		})
	}
}
