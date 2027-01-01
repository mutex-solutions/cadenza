package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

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

// Usage may go down by exactly the account's own templates and blocks.
func TestUsageMayLeaveOutOnlyItsOwnTemplates(t *testing.T) {
	b := before{
		seen: map[string][]byte{"mai /me": []byte(`{"owner_id":"o_m"}`), "mai /drafts": []byte(`{}`)},
		rows: tables{
			"templates": {rows: map[string]row{"a": {"owner_id": "o_m", "definition": "é12"}, "b": {"owner_id": "o_z", "definition": "123456"}}},
			"blocks":    {rows: map[string]row{"c": {"owner_id": "o_m", "definition": "123"}}},
		},
	}
	list := `{"accounts":[{"id":"%s","usage":{"bytes":%d}}]}`
	for name, c := range map[string]struct {
		asked, body, id string
		is, problems    int
	}{
		"both":                 {"mai /account/usage", "", "", 93, 0},
		"as admins see it":     {"owner /accounts", list, "o_m", 93, 0},
		"a byte more":          {"mai /account/usage", "", "", 92, 1},
		"a byte less":          {"mai /account/usage", "", "", 94, 1},
		"more than before":     {"mai /account/usage", "", "", 107, 1},
		"somebody else's":      {"owner /accounts", list, "o_z", 93, 1},
		"somebody without any": {"owner /accounts", list, "o_o", 99, 1},
	} {
		body := func(n int) map[string][]byte {
			if c.body != "" {
				return map[string][]byte{c.asked: fmt.Appendf(nil, c.body, c.id, n)}
			}
			return map[string][]byte{c.asked: fmt.Appendf(nil, `{"bytes":%d}`, n)}
		}
		d := compareAnswers(body(100), body(c.is))
		if _, open := d.sort(from("v0.4.1", b.upgradeAnswers())); len(open) != c.problems {
			t.Errorf("%s: %d problems, want %d", name, len(open), c.problems)
		}
		if _, open := d.sort(from("v0.4.2", b.upgradeAnswers())); len(open) != 1 {
			t.Errorf("%s: allowed a second time", name)
		}
	}
}

// Usage goes down by the files nothing names, and by nothing else.
func TestUsageLeavesOutOnlyFilesNothingNeeds(t *testing.T) {
	sha := func(c string) string { return strings.Repeat(c, 64) }
	b := before{
		seen: map[string][]byte{"mai /me": []byte(`{"owner_id":"o_m"}`), "mai /drafts": []byte(`{}`)},
		rows: tables{
			"files": {rows: map[string]row{
				"a": {"owner_id": "o_m", "sha256": sha("a"), "size": int64(10)}, "b": {"owner_id": "o_m", "sha256": sha("b"), "size": int64(20)},
				"c": {"owner_id": "o_m", "sha256": sha("c"), "size": int64(30)}, "z": {"owner_id": "o_z", "sha256": sha("a"), "size": int64(5)},
			}},
			"artifact_files": {rows: map[string]row{"a": {"owner_id": "o_m", "sha256": sha("a")}}},
			"drafts":         {rows: map[string]row{"b": {"owner_id": "o_m", "files": `[{"sha256":"` + sha("b") + `"}]`, "body": "only words: " + sha("c")}}},
			"blocks":         {rows: map[string]row{"d": {"owner_id": "o_m", "definition": "1234567"}}},
		},
	}
	for is, c := range map[int]struct {
		release  string
		problems int
	}{70: {"v0.4.1", 0}, 63: {"v0.3.28", 0}, 71: {"v0.4.1", 1}, 40: {"v0.4.1", 1}, 90: {"v0.4.1", 1}} {
		d := compareAnswers(map[string][]byte{"mai /account/usage": []byte(`{"bytes":100}`)},
			map[string][]byte{"mai /account/usage": fmt.Appendf(nil, `{"bytes":%d}`, is)})
		if _, open := d.sort(from(c.release, b.upgradeAnswers())); len(open) != c.problems {
			t.Errorf("%d from %s: %d problems, want %d", is, c.release, len(open), c.problems)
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

// Public pages of the last hour count as sent since v0.3.22: exactly those of
// the person who asks, and nothing else, may lower what is left.
func TestOnlyPagesOfTheLastHourLowerTheCopiesLeft(t *testing.T) {
	begins, to := time.UnixMilli(10_000_000_000), time.UnixMilli(10_000_060_000)
	hour := time.Hour.Milliseconds()
	page := func(owner, audience string, at int64) row {
		return row{"owner_id": owner, "audience": audience, "created_at": at}
	}
	b := before{
		lookedFrom: begins, lookedTo: to,
		seen: map[string][]byte{
			"mai /me": []byte(`{"owner_id":"o_m"}`), "mai /drafts": []byte(`{}`),
			"alex /me": []byte(`{"owner_id":"o_a"}`), "alex /drafts": []byte(`{}`),
			"omar /me": []byte(`{"owner_id":"o_o"}`), "omar /drafts": []byte(`{}`),
		},
		rows: tables{"copies": {rows: map[string]row{
			"new":     page("o_m", "public", to.UnixMilli()-hour),
			"removed": {"owner_id": "o_m", "audience": "public", "created_at": begins.UnixMilli(), "removed_at": begins.UnixMilli()},
			"old":     page("o_m", "public", begins.UnixMilli()-hour-1),
			"sent":    page("o_m", "person", begins.UnixMilli()),
			"link":    page("o_m", "link", begins.UnixMilli()),
			// It leaves the hour while the answers are read, so both numbers are right.
			"leaving": page("o_a", "public", begins.UnixMilli()-hour+1),
			"stays":   page("o_a", "public", begins.UnixMilli()),
		}}},
	}
	const path = " /artifacts/" + idA + "/copies"
	for name, c := range map[string]struct {
		asked, field, release string
		was, is, problems     int
	}{
		"both pages":                    {"mai" + path, "copies", "v0.3.21", 52, 50, 0},
		"asked for somebody else's":     {"mai probing alex" + path, "copies", "v0.3.19", 52, 50, 0},
		"none left":                     {"mai" + path, "copies", "v0.3.21", 1, 0, 0},
		"one too few":                   {"mai" + path, "copies", "v0.3.21", 52, 51, 1},
		"one too many":                  {"mai" + path, "copies", "v0.3.21", 52, 49, 1},
		"more than before":              {"mai" + path, "copies", "v0.3.21", 52, 54, 1},
		"none left too early":           {"mai" + path, "copies", "v0.3.21", 3, 0, 1},
		"a page still in the hour":      {"alex" + path, "copies", "v0.3.21", 52, 50, 0},
		"a page that left the hour":     {"alex" + path, "copies", "v0.3.21", 52, 51, 0},
		"neither":                       {"alex" + path, "copies", "v0.3.21", 52, 49, 1},
		"somebody without a page":       {"omar" + path, "copies", "v0.3.21", 52, 50, 1},
		"somebody unknown":              {"huong" + path, "copies", "v0.3.21", 52, 50, 1},
		"the invites":                   {"mai" + path, "invites", "v0.3.21", 20, 18, 1},
		"another answer":                {"mai /account/usage", "copies", "v0.3.21", 52, 50, 1},
		"the change is made already":    {"mai" + path, "copies", "v0.3.22", 52, 50, 1},
		"the same number, as it can be": {"omar" + path, "copies", "v0.3.21", 52, 52, 0},
	} {
		left := func(n int) map[string][]byte {
			return map[string][]byte{c.asked: fmt.Appendf(nil, `{"copies":[],"left":{%q:%d}}`, c.field, n)}
		}
		if _, open := compareAnswers(left(c.was), left(c.is)).sort(from(c.release, b.upgradeAnswers())); len(open) != c.problems {
			t.Errorf("%s: %d problems, want %d: %v", name, len(open), c.problems, open)
		}
	}
}
