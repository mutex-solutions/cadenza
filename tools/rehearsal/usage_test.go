package main

import "testing"

func TestUpgradeCountsOnlyNewDraftsOfThatAccount(t *testing.T) {
	b := before{seen: map[string][]byte{
		"mai /me":     []byte(`{"owner_id":"o_m"}`),
		"mai /drafts": []byte(`{"drafts":[{"id":"d_a"},{"id":"d_b","artifact_id":"t_1"}]}`),
	}}
	const usage = "mai /account/usage"
	const accounts = "owner /accounts"
	for _, tc := range []struct {
		path, old, next string
		want            int
	}{
		{usage, `{"artifacts":3}`, `{"artifacts":4}`, 0},
		{usage, `{"artifacts":3}`, `{"artifacts":5}`, 1},
		{usage, `{"artifacts":3}`, `{"artifacts":2}`, 1},
		{accounts, `{"accounts":[{"id":"o_m","usage":{"artifacts":3}}]}`, `{"accounts":[{"id":"o_m","usage":{"artifacts":4}}]}`, 0},
		{accounts, `{"accounts":[{"id":"o_z","usage":{"artifacts":3}}]}`, `{"accounts":[{"id":"o_z","usage":{"artifacts":4}}]}`, 1},
		{"mai /admin/status", `{"storage":{"detail":"disk"}}`, `{"storage":{"detail":"disk · Server secrets are not wrapped. Set CADENZA_SECRET_KEY."}}`, 0},
		{"mai /admin/status", `{"storage":{"detail":"disk"}}`, `{"storage":{"detail":"s3"}}`, 1},
	} {
		d := compareAnswers(map[string][]byte{tc.path: []byte(tc.old)}, map[string][]byte{tc.path: []byte(tc.next)})
		if _, open := d.sort(from("v0.3.10", b.upgradeAnswers())); len(open) != tc.want {
			t.Errorf("%s: %d problems, want %d", tc.path, len(open), tc.want)
		}
		if _, open := d.sort(from("v0.3.12", b.upgradeAnswers())); len(open) != 1 {
			t.Errorf("%s: allowed a second change", tc.path)
		}
	}
}

// A session may see more of its own open work after the upgrade, and nobody else's.
func TestAnAgentsListMayGainOnlyItsOwnOpenWork(t *testing.T) {
	b := before{rows: tables{"threads": {rows: map[string]row{
		"own":   {"id": idA, "session_id": "s_aaaaaaaaaaaa"},
		"other": {"id": idB, "session_id": "s_bbbbbbbbbbbb"},
		"note":  {"id": "t_cccccccccccc", "session_id": ""},
	}}}}
	const agent = "an agent of mai s_aaaaaaaaaaaa /threads"
	for name, c := range map[string]struct {
		asked, id, status, release string
		problems                   int
	}{
		"its own":                       {agent, idA, "active", "v0.3.16", 0},
		"another session's":             {agent, idB, "active", "v0.3.16", 1},
		"a note of the owner":           {agent, "t_cccccccccccc", "active", "v0.3.16", 1},
		"one that was not there before": {agent, "t_dddddddddddd", "active", "v0.3.16", 1},
		"its own, archived":             {agent, idA, "archived", "v0.3.16", 1},
		"a person's list":               {"mai /threads", idA, "active", "v0.3.16", 1},
		"the change is made already":    {agent, idA, "active", "v0.3.17", 1},
	} {
		now := []byte(`{"threads":[{"id":"` + c.id + `","status":"` + c.status + `"}]}`)
		d := compareAnswers(map[string][]byte{c.asked: []byte(`{"threads":[]}`)}, map[string][]byte{c.asked: now})
		if _, open := d.sort(from(c.release, b.upgradeAnswers())); len(open) != c.problems {
			t.Errorf("%s: %d problems, want %d", name, len(open), c.problems)
		}
	}
}

func TestFirstNotificationPositionIsTheLastOldEvent(t *testing.T) {
	b := before{rows: tables{"events": {rows: map[string]row{"a": {"seq": int64(9)}, "b": {"seq": int64(5)}}}}}
	for _, value := range []string{"8", "9", "10", "wrong"} {
		d := difference{kind: gained, where: "settings", now: row{"key": "notifications_after", "value": value}}
		if got := explain(from("v0.3.9", b.upgradeRows()), d); (got != "") != (value == "9") {
			t.Errorf("cursor %s: explanation %q", value, got)
		}
		if explain(from("v0.3.12", b.upgradeRows()), d) != "" {
			t.Error("allowed another first start")
		}
	}
}
