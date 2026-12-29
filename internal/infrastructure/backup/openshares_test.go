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
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestGoingBackProtectsSharedOriginals(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			restored, saved := restoredShares(t, eng)
			check, err := backup.CheckOpen(ctx, restored, saved)
			if err != nil {
				t.Fatal(err)
			}
			got, err := backup.CloseAgain(ctx, restored, saved, false, time.UnixMilli(7))
			if err != nil {
				t.Fatal(err)
			}
			if got.PeopleRemoved != 7 || check.PeopleRemoved != 0 {
				t.Errorf("people removed: check %d, close %d", check.PeopleRemoved, got.PeopleRemoved)
			}
			for _, out := range []backup.Reopened{check, got} {
				data, _ := json.Marshal(out)
				var report struct {
					Changes []backup.ShareChange `json:"shares"`
					Missing []backup.ShareChange `json:"missing_shares"`
				}
				if err := json.Unmarshal(data, &report); err != nil || len(report.Changes) != 19 || len(report.Missing) != 3 {
					t.Errorf("expected 19 changes and 3 missing shares: %s", data)
				}
				checkShareReport(t, report.Changes, report.Missing, data)
			}
			checkRestoredShares(t, eng, restored, saved)
		})
	}
}

// Each artifact starts with one editor and one link. Change the live server,
// save its list, then restore the untouched archive on a second server.
func restoredShares(t *testing.T, eng engine) (backup.Target, string) {
	t.Helper()
	live := eng.fresh(t)
	const person = `INSERT INTO share_people(owner_id,artifact_id,person_id,role,state,came_by,created_at) VALUES `
	const link = `INSERT INTO share_links(owner_id,artifact_id,id,role,token_hash,address_sealed,created_at) VALUES `
	seed := []string{`INSERT INTO accounts(id,email,name,role,created_at) VALUES ('o','o@example.test','','owner',1)`}
	for _, id := range []string{"keep", "removed", "left", "blocked", "down", "gone", "lower", "invite", "waiting", "off", "ended", "renewed", "deleted", "used", "reported", "shorter", "higher"} {
		seed = append(seed,
			fmt.Sprintf(`INSERT INTO accounts(id,email,name,role,created_at) VALUES ('%[1]s','%[1]s@example.test','','member',1)`, id),
			fmt.Sprintf(`INSERT INTO threads(id,owner_id,session_id,machine_id,title,status,next_seq,created_at,updated_at) VALUES ('%s','o','','','','',1,1,1)`, id),
			fmt.Sprintf(person+`('o','%[1]s','%[1]s','edit','in','link',1)`, id),
			fmt.Sprintf(link+`('o','%[1]s','%[1]s','edit','fingerprint-%[1]s','secret-address',1)`, id))
	}
	changeAt(t, eng, live, 70, seed...)
	change(t, eng, live,
		`UPDATE share_people SET state='invited' WHERE person_id='invite'`,
		`UPDATE share_people SET role='view' WHERE person_id='higher'`,
		link+`('o','keep','claimed','view','fingerprint-deleted-account','secret-address',1)`,
		`UPDATE share_links SET one_person=1 WHERE id IN ('used','claimed')`,
		// The person who accepted a one-person link can still use it after leaving.
		link+`('o','keep','used-before','view','fingerprint-claimed','secret-address',1)`,
		`UPDATE share_links SET one_person=1,used_at=2,used_by='left' WHERE id='used-before'`)
	restored, saved := restoreBefore(t, eng, live,
		`UPDATE share_people SET state='removed' WHERE person_id='removed'`,
		`UPDATE share_people SET state='left' WHERE person_id='left'`,
		`INSERT INTO share_blocks (owner_id, person_id, created_at) VALUES ('blocked','o',4)`,
		`INSERT INTO artifact_takedowns VALUES ('down','o',4)`,
		`DELETE FROM threads WHERE id='gone'`,
		`UPDATE share_people SET role='view' WHERE person_id='lower'`,
		`UPDATE share_people SET role='edit' WHERE person_id='higher'`,
		`UPDATE share_people SET ends_at=5 WHERE person_id='invite'`,
		`UPDATE share_people SET state='invited' WHERE person_id='waiting'`,
		`UPDATE share_links SET off_at=4 WHERE id IN ('off','used-before')`,
		`UPDATE share_links SET ends_at=5 WHERE id='ended'`,
		`UPDATE share_links SET token_hash='fingerprint-new' WHERE id='renewed'`,
		`UPDATE share_links SET deleted_at=4 WHERE id='deleted'`,
		`UPDATE share_links SET used_at=4,used_by='keep' WHERE id='used'`,
		// Deleting the claimant clears used_by but never clears used_at.
		`UPDATE share_links SET used_at=4,used_by='' WHERE id='claimed'`,
		takenDown("report", "/l/reported"),
		`UPDATE share_links SET role='view',ends_at=20 WHERE id='shorter'`,
		person+`('o','keep','left','view','in','link',4)`,
		link+`('o','keep','new-link','view','fingerprint-later','secret-address',4)`)
	b, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-address", "fingerprint-", "@example.test"} {
		if strings.Contains(string(b), secret) {
			t.Error("private text saved")
		}
	}
	checkLegacyList(t, restored, b)
	return restored, saved
}

func checkLegacyList(t *testing.T, restored backup.Target, b []byte) {
	t.Helper()
	dir := t.TempDir()
	var old map[string]any
	if err := json.Unmarshal(b, &old); err != nil {
		t.Fatal(err)
	}
	delete(old, "shares")
	legacy := filepath.Join(dir, "old.json")
	data, _ := json.Marshal(old)
	if err := os.WriteFile(legacy, data, 0600); err != nil {
		t.Fatal(err)
	}
	was, err := backup.CloseAgain(ctx, restored, legacy, false, time.UnixMilli(6))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(was.Warning, "cannot check") || len(was.Shares) != 0 {
		t.Error("old list did not warn")
	}
}

func checkRestoredShares(t *testing.T, eng engine, restored backup.Target, saved string) {
	t.Helper()
	db := eng.raw(t, restored)
	for q, want := range map[string]string{
		`SELECT person_id FROM share_people WHERE state='removed'`:            "[blocked down gone invite removed waiting]",
		`SELECT person_id FROM share_people WHERE state='left'`:               "[left]",
		`SELECT person_id FROM share_people WHERE state='in' AND role='view'`: "[higher lower]",
		`SELECT id FROM share_links WHERE deleted_at=7`:                       "[claimed deleted down ended gone off renewed reported used used-before]",
		`SELECT id FROM share_links WHERE role='view' AND ends_at=20`:         "[shorter]",
		`SELECT person_id FROM share_people WHERE state='in' AND role='edit'`: "[deleted ended keep off renewed reported shorter used]",
		`SELECT id FROM share_links WHERE id='new-link'`:                      "[]",
	} {
		if rows := fmt.Sprint(tableRows(t, db, "("+q+") AS x")); rows != want {
			t.Errorf("%s: got %s, want %s", q, rows, want)
		}
	}
	again, err := backup.CheckOpen(ctx, restored, saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Shares) != 0 {
		t.Errorf("changes remain: %v", again.Shares)
	}
}

func checkShareReport(t *testing.T, changes, missing []backup.ShareChange, data []byte) {
	t.Helper()
	want := map[string]string{
		"left/left/": "left", "lower/lower/": "Can view", "shorter//shorter": "earlier end",
		"keep//claimed": "stops working", "keep//used-before": "stops working",
	}
	for _, id := range []string{"blocked", "down", "gone", "invite", "removed", "waiting"} {
		want[id+"/"+id+"/"] = "new invitation"
	}
	for _, id := range []string{"deleted", "down", "ended", "gone", "off", "renewed", "reported", "used"} {
		want[id+"//"+id] = "stops working"
	}
	checkNotices(t, changes, want)
	checkNotices(t, missing, map[string]string{"keep/left/": "Share again", "keep//new-link": "Share again", "renewed//renewed": "Share again"})
	for _, secret := range []string{`"mark"`, "secret-address", "fingerprint-", "@example.test", kernel.HashSecret("fingerprint-renewed"), kernel.HashSecret("fingerprint-new")} {
		if strings.Contains(string(data), secret) {
			t.Error("private link or address in owner report")
		}
	}
}

func checkNotices(t *testing.T, changes []backup.ShareChange, want map[string]string) {
	t.Helper()
	for _, c := range changes {
		key := c.Artifact + "/" + c.Person + "/" + c.Link
		if text, ok := want[key]; !ok || c.Owner != "o" || !strings.Contains(c.Notice, text) {
			t.Errorf("wrong owner or notice: %+v, wanted %q for %s", c, text, key)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Errorf("missing notices: %v", want)
	}
}
