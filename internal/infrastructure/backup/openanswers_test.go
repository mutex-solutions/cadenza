package backup_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// reports is what a list or a close says, as the operator reads it.
func reports(t *testing.T, r backup.Reopened) map[string]any {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func rowsAre(t *testing.T, eng engine, tg backup.Target, want map[string]string) {
	t.Helper()
	db := eng.raw(t, tg)
	for q, w := range want {
		if got := fmt.Sprint(tableRows(t, db, "("+q+") AS x")); got != w {
			t.Errorf("%s: %s, want %s", q, got, w)
		}
	}
}

// withInvites is a server where everything below was still open: member links,
// invitations by email to the server and to a copy, and an address (allowed)
// that stopped invitations before the backup.
func withInvites(t *testing.T, eng engine) backup.Target {
	t.Helper()
	live := eng.fresh(t)
	seed := []string{
		`INSERT INTO accounts (id, email, name, role, created_at) VALUES ('o', 'o@x.test', '', 'owner', 1)`,
		`INSERT INTO invite_stops (email, created_at) VALUES ('allowed@x.test', 1), ('still@x.test', 1)`,
	}
	for _, id := range []string{"keep", "back", "used", "ended"} {
		seed = append(seed,
			fmt.Sprintf(`INSERT INTO invites (id, token_hash, email, role, invited_by, created_at, expires_at, accepted_by)
				VALUES ('%[1]s', 'server-%[1]s', '%[1]s@x.test', 'member', 'o', 1, 900, '')`, id),
			fmt.Sprintf(`INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at, email_only)
				VALUES ('%[1]s', 'o', '%[1]s@x.test', 'c', 'share-%[1]s', 1, 900, 1)`, id),
			fmt.Sprintf(`INSERT INTO invite_links (id, token_hash, invited_by, created_at, expires_at, people) VALUES ('%[1]s', 'link-%[1]s', 'o', 1, 900, 1)`, id))
	}
	// The stop link in an email to an account is no invitation.
	seed = append(seed, `INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at, email_only)
		VALUES ('stoplink', 'o', 'o@x.test', 'c', 'share-stoplink', 1, 1, 0)`)
	changeAt(t, eng, live, 91, seed...)
	return live
}

// what happened to them after the backup.
var invitesClosed = []string{
	`UPDATE invites SET closed_at = 3 WHERE id = 'back'`, `UPDATE invites SET closed_at = 3, accepted_by = 'n' WHERE id = 'used'`, `DELETE FROM invites WHERE id = 'ended'`,
	`UPDATE share_invites SET expires_at = 3 WHERE id = 'back'`, `UPDATE share_invites SET claimed_at = 3 WHERE id = 'used'`, `DELETE FROM share_invites WHERE id = 'ended'`,
	`UPDATE invite_links SET ended = 1 WHERE id = 'back'`, `UPDATE invite_links SET used = 1 WHERE id = 'used'`, `DELETE FROM invite_links WHERE id = 'ended'`,
	`INSERT INTO invite_stops (email, created_at) VALUES ('stopped@x.test', 3)`, `DELETE FROM invite_stops WHERE email = 'allowed@x.test'`,
}

const stops = `SELECT email FROM invite_stops`

// An address that stopped all invitations is still stopped after a restore, an
// invitation that was taken back or used opens nothing again, and whoever
// allowed invitations again isn't stopped by the older data.
func TestGoingBackKeepsInvitationsClosed(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			restored, saved := restoreBefore(t, eng, withInvites(t, eng), invitesClosed...)
			rowsAre(t, eng, restored, map[string]string{stops: "[allowed@x.test still@x.test]"})
			check, err := backup.CheckOpen(ctx, restored, saved)
			if err != nil {
				t.Fatal(err)
			}
			closed, err := backup.CloseAgain(ctx, restored, saved, false, time.UnixMilli(7))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range []backup.Reopened{check, closed} {
				got := reports(t, r)
				if s := fmt.Sprint(got["access"], got["invite_stops"]); s != "map[invitations:3 invite_links:3 share_invitations:3] map[allowed_again:1 stopped_again:1]" || r.Warning != "" {
					t.Errorf("listed %s %q", s, r.Warning)
				}
			}
			rowsAre(t, eng, restored, map[string]string{
				stops: "[still@x.test stopped@x.test]",
				`SELECT id FROM invites WHERE closed_at IS NULL`:                                         "[keep]",
				`SELECT id FROM share_invites WHERE claimed_at IS NULL AND expires_at > 7`:               "[keep]",
				`SELECT id FROM share_invites WHERE expires_at > created_at`:                             "[back ended keep used]",
				`SELECT id FROM invite_links WHERE ended = 0 AND used < people`:                          "[keep]",
				`SELECT CAST(created_at AS TEXT) AS at FROM invite_stops WHERE email = 'stopped@x.test'`: "[3]",
			})
			again, err := backup.CheckOpen(ctx, restored, saved)
			if s := fmt.Sprint(reports(t, again)["access"], reports(t, again)["invite_stops"]); err != nil || s != "map[] map[]" {
				t.Errorf("still open: %s %v", s, err)
			}
		})
	}
}

// Closing once more with the same list, after the server ran, leaves alone what
// people decided since.
func TestClosingOnceMoreDoesNotStopWhoAllowedInvitationsSince(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			restored, saved := restoreBefore(t, eng, withInvites(t, eng), invitesClosed...)
			for _, at := range []int64{7, 9} {
				if _, err := backup.CloseAgain(ctx, restored, saved, false, time.UnixMilli(at)); err != nil {
					t.Fatal(err)
				}
				change(t, eng, restored, `DELETE FROM invite_stops WHERE email = 'stopped@x.test'`)
				rowsAre(t, eng, restored, map[string]string{stops: "[still@x.test]"})
				if at == 9 {
					continue
				}
				change(t, eng, restored, `INSERT INTO invite_stops (email, created_at) VALUES ('new@x.test', 8)`)
				if _, err := backup.CloseAgain(ctx, restored, saved, false, time.UnixMilli(8)); err != nil {
					t.Fatal(err)
				}
				rowsAre(t, eng, restored, map[string]string{stops: "[new@x.test still@x.test]"})
				change(t, eng, restored, `DELETE FROM invite_stops WHERE email = 'new@x.test'`)
			}
		})
	}
}

// What somebody took out of their library, turned down or lost since the
// backup stays so, for copies and for public pages they were told about.
func TestGoingBackKeepsCopiesOutOfTheLibrary(t *testing.T) {
	const page = `INSERT INTO shared_pages (copy_id, person_id, from_id, state, prev_state, created_at, updated_at) VALUES `
	const reader = `INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, created_at, updated_at) VALUES `
	const states = ` ORDER BY person_id`
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			live := eng.fresh(t)
			seed := []string{`INSERT INTO accounts (id, email, name, role, created_at) VALUES ('o', 'o@x.test', '', 'owner', 1)`,
				`INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
					VALUES ('c', 'o', 'c', 'person', '{}', '{}', '', '', 1, 1), ('p', 'o', 'p', 'public', '{}', '{}', '', '', 1, 1)`}
			for _, id := range []string{"blocked", "declined", "later", "keeps", "out", "removed", "undone", "waits"} {
				state := "accepted"
				if id == "declined" || id == "waits" {
					state = "request"
				}
				if id == "undone" {
					state = "removed" // before the backup
				}
				seed = append(seed, fmt.Sprintf(`INSERT INTO accounts (id, email, name, role, created_at) VALUES ('%[1]s', '%[1]s@x.test', '', 'member', 1)`, id),
					fmt.Sprintf(reader+`('c', '%s', '%s', '', 0, 1, 1)`, id, state), fmt.Sprintf(page+`('p', '%s', 'o', '%s', '', 1, 1)`, id, state))
			}
			seed = append(seed, `INSERT INTO accounts (id, email, name, role, created_at) VALUES ('joined', 'joined@x.test', '', 'member', 1)`)
			changeAt(t, eng, live, 91, seed...)
			var since []string
			for _, table := range []string{"copy_recipients", "shared_pages"} {
				since = append(since,
					`UPDATE `+table+` SET state = 'removed', prev_state = 'accepted', updated_at = 3 WHERE person_id IN ('removed', 'later')`,
					`UPDATE `+table+` SET state = 'declined', prev_state = 'request', updated_at = 3 WHERE person_id = 'declined'`,
					`UPDATE `+table+` SET state = 'blocked', prev_state = 'accepted', updated_at = 3 WHERE person_id = 'blocked'`,
					`UPDATE `+table+` SET state = 'accepted', prev_state = '', updated_at = 3 WHERE person_id = 'undone'`)
			}
			since = append(since, `UPDATE copy_recipients SET state = 'taken_out', prev_state = '', updated_at = 3 WHERE person_id = 'out'`,
				// Somebody who first used the link after the backup, and was taken out.
				reader+`('c', 'joined', 'taken_out', '', 0, 2, 3), ('c', 'nobody', 'taken_out', '', 0, 2, 3)`)
			restored, saved := restoreBefore(t, eng, live, since...)
			// The server ran before the list was used: that answer is newer.
			change(t, eng, restored, `UPDATE copy_recipients SET prev_state = 'request', updated_at = 6 WHERE person_id = 'later'`)

			check, err := backup.CheckOpen(ctx, restored, saved)
			if err != nil {
				t.Fatal(err)
			}
			closed, err := backup.CloseAgain(ctx, restored, saved, false, time.UnixMilli(7))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range []backup.Reopened{check, closed} {
				if list, _ := reports(t, r)["library"].([]any); len(list) != 9 {
					t.Errorf("listed %d: %v", len(list), list)
				}
			}
			rowsAre(t, eng, restored, map[string]string{
				`SELECT person_id || ' ' || state || ' ' || prev_state AS s FROM copy_recipients` + states: "[blocked blocked accepted declined declined request " +
					"joined taken_out  keeps accepted  later accepted request out taken_out  removed removed accepted undone removed  waits request ]",
				`SELECT person_id || ' ' || state || ' ' || prev_state AS s FROM shared_pages` + states: "[blocked blocked accepted declined declined request " +
					"keeps accepted  later removed accepted out accepted  removed removed accepted undone removed  waits request ]",
			})
			again, err := backup.CheckOpen(ctx, restored, saved)
			if list, _ := reports(t, again)["library"].([]any); err != nil || len(list) != 0 {
				t.Errorf("still open: %v %v", list, err)
			}
		})
	}
}

// A list from before v0.3.26 closes what it knows. It says that it can't tell
// about the rest, and leaves that alone.
func TestAnEarlierListClosesNoInvitations(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			restored, saved := restoreBefore(t, eng, withInvites(t, eng), invitesClosed...)
			b, err := os.ReadFile(saved)
			if err != nil {
				t.Fatal(err)
			}
			var list map[string]json.RawMessage
			if err := json.Unmarshal(b, &list); err != nil {
				t.Fatal(err)
			}
			// What a v0.3.25 list has.
			for key := range list {
				if !strings.Contains(" access open_links_format saved_at server links accounts shares ", " "+key+" ") {
					delete(list, key)
				}
			}
			if b, err = json.Marshal(list); err != nil {
				t.Fatal(err)
			}
			earlier := filepath.Join(t.TempDir(), "earlier.json")
			if err := os.WriteFile(earlier, b, 0o600); err != nil {
				t.Fatal(err)
			}
			delete(list, "access")
			old, err := json.Marshal(list)
			if err != nil {
				t.Fatal(err)
			}
			oldest := filepath.Join(t.TempDir(), "oldest.json")
			if err := os.WriteFile(oldest, old, 0o600); err != nil {
				t.Fatal(err)
			}
			check, err := backup.CheckOpen(ctx, restored, oldest)
			if err != nil || check.Warning != "This list cannot check sign-ins or machines. This list cannot check invitations, who stopped them, or what people took out of their library. Use a new list from the later database." {
				t.Errorf("oldest list: %q %v", check.Warning, err)
			}
			got, err := backup.CloseAgain(ctx, restored, earlier, false, time.UnixMilli(7))
			if err != nil || !strings.Contains(got.Warning, "cannot check invitations") || len(got.Access) != 0 {
				t.Errorf("%v %q %v", got.Access, got.Warning, err)
			}
			rowsAre(t, eng, restored, map[string]string{
				stops: "[allowed@x.test still@x.test]", `SELECT id FROM invites WHERE closed_at IS NULL`: "[back ended keep used]",
				`SELECT id FROM share_invites WHERE expires_at = 900`: "[back ended keep used]", `SELECT id FROM invite_links WHERE ended = 0`: "[back ended keep used]"})
		})
	}
}

// The database of an earlier release has no member links and no pages somebody
// was told about; what it has is closed all the same, without an upgrade.
func TestGoingBackToAnEarlierReleaseKeepsInvitationsClosed(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			newer, restored := olderServer(t, eng), olderServer(t, eng)
			for _, tg := range []backup.Target{newer, restored} {
				change(t, eng, tg, `INSERT INTO invites (id, token_hash, email, role, invited_by, created_at, expires_at, accepted_by) VALUES ('i', 'h', 'i@x.test', 'member', 'o', 1, 900, '')`,
					`INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, created_at, updated_at) VALUES ('sent', 'left', 'accepted', '', 0, 1, 1)`)
			}
			change(t, eng, newer, `UPDATE invites SET closed_at = 3`, `INSERT INTO invite_stops (email, created_at) VALUES ('i@x.test', 3)`,
				`UPDATE copy_recipients SET state = 'removed', prev_state = 'accepted', updated_at = 3`)
			saved := filepath.Join(t.TempDir(), "open.json")
			if _, _, err := backup.SaveOpen(ctx, newer, saved, time.UnixMilli(5)); err != nil {
				t.Fatal(err)
			}
			if _, err := backup.CloseAgain(ctx, restored, saved, false, time.UnixMilli(7)); err != nil {
				t.Fatal(err)
			}
			rowsAre(t, eng, restored, map[string]string{stops: "[i@x.test]", `SELECT id FROM invites WHERE closed_at = 7`: "[i]", `SELECT state FROM copy_recipients`: "[removed]"})
			if v, err := sqlstore.SchemaVersion(ctx, eng.raw(t, restored)); err != nil || v != olderSchema {
				t.Errorf("schema %d %v", v, err)
			}
		})
	}
}
