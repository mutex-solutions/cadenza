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
		if _, open := d.sort(from("v0.3.11", b.upgradeAnswers())); len(open) != 1 {
			t.Errorf("%s: allowed a second change", tc.path)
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
		if explain(from("v0.3.11", b.upgradeRows()), d) != "" {
			t.Error("allowed another first start")
		}
	}
}
