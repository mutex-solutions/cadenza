package backup_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestGoingBackReportsMembershipLostToPendingInvitation(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			live := eng.fresh(t)
			changeAt(t, eng, live, 70,
				`INSERT INTO accounts(id,email,name,role,created_at) VALUES ('o','o@example.test','','owner',1),('p','p@example.test','','member',1)`,
				`INSERT INTO threads(id,owner_id,session_id,machine_id,title,status,next_seq,created_at,updated_at) VALUES ('a','o','','','','',1,1,1)`,
				`INSERT INTO share_people(owner_id,artifact_id,person_id,role,state,came_by,created_at,ends_at) VALUES ('o','a','p','view','invited','handle',1,30)`)
			restored, saved := restoreBefore(t, eng, live, `UPDATE share_people SET state='in', accepted_at=3`)
			for _, got := range checkAndClose(t, restored, saved) {
				if len(got.MissingShares) != 1 {
					t.Errorf("accepted member now only invited: missing_shares = %v, want notice for p", got.MissingShares)
					continue
				}
				m := got.MissingShares[0]
				if m.Owner != "o" || m.Artifact != "a" || m.Person != "p" || m.Link != "" ||
					!strings.Contains(m.Notice, "invitation") || !strings.Contains(m.Notice, "accept again") {
					t.Errorf("want the owner told that p must accept again: %+v", m)
				}
			}
			var state string
			if err := eng.raw(t, restored).QueryRow(`SELECT state FROM share_people`).Scan(&state); err != nil || state != "invited" {
				t.Errorf("invitation did not stay pending: %q, %v", state, err)
			}
		})
	}
}

func restoreBefore(t *testing.T, eng engine, live backup.Target, changes ...string) (backup.Target, string) {
	t.Helper()
	restored, dir := eng.fresh(t), t.TempDir()
	archive, saved := filepath.Join(dir, "before.tar.gz"), filepath.Join(dir, "list.json")
	if _, err := backup.Create(ctx, live, archive, "0.3.10"); err != nil {
		t.Fatal(err)
	}
	change(t, eng, live, changes...)
	if _, _, err := backup.SaveOpen(ctx, live, saved, time.UnixMilli(5)); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(ctx, restored, archive, false); err != nil {
		t.Fatal(err)
	}
	return restored, saved
}

func checkAndClose(t *testing.T, restored backup.Target, saved string) []backup.Reopened {
	t.Helper()
	check, err := backup.CheckOpen(ctx, restored, saved)
	if err != nil {
		t.Fatal(err)
	}
	closeReport, err := backup.CloseAgain(ctx, restored, saved, false, time.UnixMilli(6))
	if err != nil {
		t.Fatal(err)
	}
	again, err := backup.CheckOpen(ctx, restored, saved)
	if err != nil || len(again.Shares) != 0 {
		t.Errorf("changes remain: %v, %v", again.Shares, err)
	}
	return []backup.Reopened{check, closeReport, again}
}

// The same edit link survives. An owner removal must outlast the backup,
// while a person who left can accept again, subject to the owner's limit.
func TestGoingBackKeepsPersonalLimitsOnAGroupLink(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			live := eng.fresh(t)
			const person = `INSERT INTO share_people(owner_id,artifact_id,person_id,role,state,came_by,created_at,owner_set) VALUES `
			changeAt(t, eng, live, 70,
				`INSERT INTO accounts(id,email,name,role,created_at) VALUES ('o','o@x.test','','owner',1),
				('new','n@x.test','','member',1),('out','o2@x.test','','member',1),('left','l@x.test','','member',1),
				('ended','e@x.test','','member',1),('declined','d2@x.test','','member',1),
				('cap','c@x.test','','member',1),('before','b2@x.test','','member',1),('view','v@x.test','','member',1),('both','b@x.test','','member',1),('old','d@x.test','','member',1)`,
				`INSERT INTO share_profiles(owner_id,handle,name,email,who_can_send) SELECT id,'user_'||id,'',email,'approve' FROM accounts`,
				`INSERT INTO threads(id,owner_id,session_id,machine_id,title,status,next_seq,created_at,updated_at) VALUES ('a','o','','','','',1,1,1)`,
				`INSERT INTO share_links(owner_id,artifact_id,id,role,token_hash,address_sealed,created_at) VALUES ('o','a','group','edit','`+kernel.HashSecret("group-token")+`','sealed',1)`,
				person+`('o','a','out','edit','left','link',1,0),('o','a','left','edit','in','link',1,0),
				('o','a','before','edit','left','link',1,0),('o','a','view','view','in','link',1,0),('o','a','both','edit','in','link',1,0),('o','a','old','view','removed','link',1,0)`)
			restored, saved := restoreBefore(t, eng, live,
				`UPDATE share_people SET state='removed' WHERE person_id='out'`,
				person+`('o','a','cap','view','left','link',3,1),('o','a','ended','view','invited','handle',3,1),
				('o','a','declined','view','declined','handle',3,1)`,
				`UPDATE share_people SET ends_at=4 WHERE person_id='ended'`,
				`UPDATE share_people SET role='view',owner_set=1,state='invited',ends_at=30 WHERE person_id='before'`,
				`UPDATE share_people SET state='left' WHERE person_id IN ('left','both','old')`,
				`UPDATE share_people SET role='view',owner_set=1 WHERE person_id IN ('view','both')`,
				`INSERT INTO accounts(id,email,name,role,created_at) VALUES ('later','later@x.test','','member',3)`,
				`INSERT INTO threads(id,owner_id,session_id,machine_id,title,status,next_seq,created_at,updated_at) VALUES ('later','o','','','','',1,3,3)`,
				person+`('o','a','new','edit','removed','link',3,0),('o','a','later','view','removed','link',3,0),('o','later','new','view','removed','link',3,0)`)
			reports := checkAndClose(t, restored, saved)
			for _, got := range reports[:2] {
				checkNotices(t, got.Shares, map[string]string{"a/new/": "removed", "a/out/": "removed", "a/left/": "left", "a/view/": "Can view", "a/both/": "Can view",
					"a/cap/": "Can view", "a/before/": "Can view", "a/ended/": "Can view", "a/declined/": "Can view"})
				checkNotices(t, got.MissingShares, map[string]string{"a/before/": "Share again"})
			}
			if reports[0].PeopleRemoved != 0 || reports[1].PeopleRemoved != 2 {
				t.Errorf("only two active members lost access: %v", reports)
			}
			checkGroupLink(t, eng.open(t, restored))
		})
	}
}

func checkGroupLink(t *testing.T, st stores) {
	t.Helper()
	defer st.Close()
	clock := kernel.NewFakeClock(time.UnixMilli(10))
	accounts := account.NewService(account.Deps{Store: st.Account(), Clock: clock, Config: account.Config{DefaultMode: account.ModePublic}})
	svc := sharing.NewService(sharing.Deps{Store: st.Sharing(), Accounts: accounts, Clock: clock, Publisher: eventlog.NewBus(0)})
	for id, state := range map[kernel.OwnerID]string{"new": "removed", "out": "removed", "old": "removed", "left": "left", "view": "in", "both": "left",
		"cap": "left", "before": "left", "ended": "declined", "declined": "declined"} {
		row, err := st.Sharing().GetSharePerson(ctx, "a", id)
		if err != nil || row.State != state {
			t.Errorf("%s: got %q, %v, want %s", id, row.State, err, state)
		}
		if state == "declined" && (row.EndsAt.IsZero() || row.EndsAt.After(clock.Now()) || !row.AcceptedAt.IsZero()) {
			t.Errorf("%s: restored a request or a response: %+v", id, row)
		}
		if id == "view" {
			if !row.OwnerSet || row.Role != "view" {
				t.Errorf("lost explicit view choice: %+v", row)
			}
			if err := st.Sharing().SetShareState(ctx, row, "left"); err != nil {
				t.Fatal(err)
			}
		}
		checkReturn(t, svc, id, state)
	}
}

func checkReturn(t *testing.T, svc *sharing.Service, id kernel.OwnerID, state string) {
	t.Helper()
	item, err := svc.AcceptShareLink(ctx, id, "group-token", "")
	if state == "removed" {
		if !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: removed person got %q, %v", id, item.Role, err)
		}
		return
	}
	want := "view"
	if id == "left" {
		want = "edit"
	}
	if err != nil || item.Role != want {
		t.Errorf("%s: accepted with %q, %v, want %s", id, item.Role, err, want)
	}
}

func TestLaterPasswordSurvivesSecondClose(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			live := eng.fresh(t)
			change(t, eng, live,
				`INSERT INTO accounts(id,email,name,role,created_at) VALUES ('o','o@example.test','','owner',1)`,
				`INSERT INTO owners(id,password_hash,created_at) VALUES ('o','old',1)`)
			restored, saved := restoreBefore(t, eng, live, `UPDATE owners SET password_hash='changed'`)
			if got := checkAndClose(t, restored, saved); got[1].Access["owner_password"] != 1 || len(got[2].Access) != 0 {
				t.Fatal("first close did not clear the restored password")
			}
			change(t, eng, restored, `UPDATE owners SET password_hash='fresh'`)
			check, err := backup.CheckOpen(ctx, restored, saved)
			if err != nil || len(check.Access) != 0 || strings.Contains(check.Warning, "reset-password") {
				t.Errorf("check flags the replacement password: %+v, %v", check, err)
			}
			closed, err := backup.CloseAgain(ctx, restored, saved, true, time.UnixMilli(8))
			if err != nil || len(closed.Access) != 0 {
				t.Errorf("second close reports access changes: %+v, %v", closed, err)
			}
			var fresh bool
			if err := eng.raw(t, restored).QueryRow(`SELECT password_hash='fresh' FROM owners`).Scan(&fresh); err != nil || !fresh {
				t.Fatalf("second close cleared fresh owner password: %v", err)
			}
			later := filepath.Join(t.TempDir(), "later.json")
			if _, _, err := backup.SaveOpen(ctx, live, later, time.UnixMilli(9)); err != nil {
				t.Fatal(err)
			}
			if got, err := backup.CheckOpen(ctx, restored, later); err != nil || got.Access["owner_password"] != 1 {
				t.Errorf("a different list skipped the password check: %+v, %v", got, err)
			}
		})
	}
}

func TestGoingBackKeepsSignouts(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			live := eng.fresh(t)
			changeAt(t, eng, live, 70,
				`INSERT INTO accounts(id,email,name,role,created_at) VALUES ('o','o@example.test','','owner',1)`,
				`INSERT INTO machines(id,owner_id,name,key_hash,created_at,last_seen_at) VALUES ('m','o','','hash',1,1),('live','o','','other',1,1)`,
				`INSERT INTO signin_devices(id,owner_id,kind,name,location,method,token_hash,token_expires_at,created_at,last_used_at,expires_at,idle_ms) VALUES ('d','o','','','','','token',10,1,1,10,0)`,
				`INSERT INTO agent_sessions(id,owner_id,machine_id,agent,external_id,cwd,repo,key_hash,created_at,last_used_at) VALUES ('a','o','live','agent','ext','','','session',1,1)`,
				`INSERT INTO passkeys (id,owner_id,name,public_key,sign_count,aaguid,transports,backup_eligible,backup_state,created_at,last_used_at) VALUES ('p','o','','public',0,'','',FALSE,FALSE,1,1)`,
				`INSERT INTO recovery_codes(code_hash,owner_id,created_at) VALUES ('code','o',1)`,
				`INSERT INTO owners(id,password_hash,created_at) VALUES ('o','old',1)`)
			restored, saved := restoreBefore(t, eng, live, `UPDATE machines SET removed_at=3 WHERE id='m'`, `UPDATE signin_devices SET ended_at=3`, `UPDATE recovery_codes SET used_at=3`, `UPDATE owners SET password_hash='new'`, `DELETE FROM passkeys`, `UPDATE agent_sessions SET revoked_at=3`)
			checkAndClose(t, restored, saved)
			db := eng.raw(t, restored)
			for _, q := range []string{`machines WHERE removed_at IS NULL AND id='m'`, `machines WHERE removed_at IS NOT NULL AND id='live'`, `signin_devices WHERE ended_at IS NULL`, `recovery_codes WHERE used_at IS NULL`, `owners WHERE password_hash<>''`, `agent_sessions WHERE revoked_at IS NULL`, `passkeys`} {
				var n int
				if err := db.QueryRow("SELECT COUNT(*) FROM " + q).Scan(&n); err != nil {
					t.Fatal(err)
				}
				if n != 0 {
					t.Errorf("unexpected access: %s", q)
				}
			}
		})
	}
}

func TestKeySnapshot(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			live := eng.fresh(t)
			s := eng.open(t, live)
			defer s.Close()
			keys, ok := s.(interface {
				ConfigureSecrets(context.Context, []byte, []byte, map[string]string) error
			})
			if !ok {
				t.Fatal("store cannot wrap secrets")
			}
			key := make([]byte, 32)
			if err := s.Access().SaveSigninSettings(ctx, []byte(`{"sso":{"client_secret":"example"}}`), time.UnixMilli(1)); err != nil {
				t.Fatal(err)
			}
			if err := keys.ConfigureSecrets(ctx, nil, key, nil); err != nil {
				t.Fatal(err)
			}
			next := make([]byte, 32)
			next[0] = 1
			if err := keys.ConfigureSecrets(ctx, key, next, nil); err != nil {
				t.Fatal(err)
			}
			var value string
			if err := eng.raw(t, live).QueryRow(`SELECT data FROM signin_settings`).Scan(&value); err != nil || !strings.HasPrefix(value, "v1.") {
				t.Fatalf("sign-in settings not wrapped: %v", err)
			}
			file := filepath.Join(t.TempDir(), "backup.tar.gz")
			m, err := backup.Create(ctx, live, file, "0.3.11")
			if err != nil {
				t.Fatal(err)
			}
			b, err := json.Marshal(m)
			if err != nil || !strings.Contains(string(b), `"secrets_wrapped":true`) || !strings.Contains(string(b), `"key_fingerprint":`) {
				t.Fatal("missing backup fingerprint")
			}
			restored := eng.fresh(t)
			if _, err := backup.Restore(ctx, restored, file, false); err == nil || !strings.Contains(err.Error(), "CADENZA_SECRET_KEY") {
				t.Errorf("restore without a key: %v", err)
			}
		})
	}
}
