package backup_test

import "testing"

func TestRestoreKeepsHelperDecisions(t *testing.T) {
	for _, eng := range engines() {
		t.Run(eng.name, func(t *testing.T) {
			live := eng.fresh(t)
			changeAt(t, eng, live, 95, `INSERT INTO accounts(id,email,name,role,created_at) VALUES ('o','o@example.test','','owner',1)`,
				`INSERT INTO key_helpers(owner_id,machine_id,helper_id,verify_key,statement,signature,state,created_at,changed_at) VALUES
 ('o','a','a','one','','','allowed',1,1),('o','b','b','two','','','allowed',1,1),('o','c','c','three','','','allowed',1,1),('o','d','d','four','','','allowed',1,1)`)
			restored, saved := restoreBefore(t, eng, live, `UPDATE key_helpers SET state='nomatch' WHERE machine_id='d'`, `UPDATE key_helpers SET state='blocked' WHERE machine_id='a'`, `UPDATE key_helpers SET state='removed' WHERE machine_id='b'`, `INSERT INTO key_removed_helpers(owner_id,verify_key,removed_at) VALUES ('o','two',4),('o','earlier',3)`)
			got := checkAndClose(t, restored, saved)
			if got[0].Access["key_helpers"] != 3 || got[1].Access["key_removed_helpers"] != 2 || len(got[2].Access) != 0 {
				t.Errorf("helper counts: %v", got)
			}
			db := eng.raw(t, restored)
			for machine, want := range map[string]string{"a": "blocked", "b": "removed", "c": "allowed", "d": "nomatch"} {
				var state string
				if err := db.QueryRow(`SELECT state FROM key_helpers WHERE machine_id=$1`, machine).Scan(&state); err != nil || state != want {
					t.Errorf("%s: %s, want %s: %v", machine, state, want, err)
				}
			}
			var n int
			if err := db.QueryRow(`SELECT count(*) FROM key_removed_helpers WHERE verify_key IN ('two','earlier')`).Scan(&n); err != nil || n != 2 {
				t.Errorf("removed: %d %v", n, err)
			}
		})
	}
}
