package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	idA = "t_aaaaaaaaaaaa"
	idB = "t_bbbbbbbbbbbb"
)

func TestCompareAnswers(t *testing.T) {
	cases := []struct {
		name, before, after string
		want                string // "kind where", joined
	}{
		{"the same", `{"a":1,"items":[{"id":"` + idA + `"}]}`, `{"items":[{"id":"` + idA + `"}],"a":1}`, ""},
		{"another value", `{"a":{"b":1}}`, `{"a":{"b":2}}`, "changed owner /x a b"},
		{"a field gone", `{"a":1}`, `{}`, "lost owner /x a"},
		{"a field old servers did not send", `{}`, `{"a":1}`, "new field a person /x a"},
		{"an item gone is one difference, though the others move up", `{"l":[{"id":"1","v":1},{"id":"2","v":2}]}`, `{"l":[{"id":"2","v":2}]}`, "lost owner /x l[]"},
		{"an item more", `{"l":[{"id":"1"}]}`, `{"l":[{"id":"1"},{"id":"2"}]}`, "gained owner /x l[]"},
		{"another order", `{"l":[{"id":"1"},{"id":"2"}]}`, `{"l":[{"id":"2"},{"id":"1"}]}`, "changed owner /x l"},
		{"two of the same moment the other way round", `{"l":[{"id":"1","updated_at":5},{"id":"2","updated_at":5}]}`, `{"l":[{"id":"2","updated_at":5},{"id":"1","updated_at":5}]}`, ""},
		{"two made at the same moment the other way round", `{"l":[{"id":"1","created_at":5},{"id":"2","created_at":5}]}`, `{"l":[{"id":"2","created_at":5},{"id":"1","created_at":5}]}`, ""},
		{"two moments the other way round", `{"l":[{"id":"1","updated_at":6},{"id":"2","updated_at":5}]}`, `{"l":[{"id":"2","updated_at":5},{"id":"1","updated_at":6}]}`, "changed owner /x l"},
		{"a list without ids", `{"l":["a"]}`, `{"l":["a","b"]}`, "changed owner /x l"},
		{"a link signed again", `{"u":"/f/x?exp=1&sig=a&name=n"}`, `{"u":"/f/x?exp=2&sig=b&name=n"}`, ""},
		{"a link to another file", `{"u":"/f/x?exp=1&sig=a"}`, `{"u":"/f/y?exp=2&sig=b"}`, "changed owner /x u"},
		{"refused now", `{"a":1}`, `{"status":404,"kind":"not_found"}`, "new field a person /x kind, new field a person /x status, lost owner /x a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, open := compareAnswers(map[string][]byte{"owner /x": []byte(c.before)}, map[string][]byte{"owner /x": []byte(c.after)}).sort(nil)
			var got []string
			for _, g := range open {
				got = append(got, g.kind+" "+g.where)
			}
			if s := strings.Join(got, ", "); s != c.want {
				t.Errorf("got %q, want %q", s, c.want)
			}
		})
	}
}

func TestAnswersThatCameOrWentAreFound(t *testing.T) {
	before := map[string][]byte{"mai /threads/" + idA: []byte(`{}`)}
	after := map[string][]byte{"mai /threads/" + idB: []byte(`{}`)}
	d := compareAnswers(before, after)
	if len(d) != 2 || d[0].kind != lost || d[1].kind != gained || d[0].where != "mai /threads/{id}" {
		t.Errorf("got %+v", d)
	}
}

func TestAServerThatDropsAFeatureIsAProblem(t *testing.T) {
	for is, problems := range map[string]int{`["a","b","c"]`: 0, `["a","c"]`: 1} {
		d := differences{{where: "anyone /version features", kind: changed, was: `["a","b"]`, is: is}}
		if _, open := d.sort(answerRules); len(open) != problems {
			t.Errorf("%s: %d problems, want %d", is, len(open), problems)
		}
	}
}

func TestAnAgentHearingOfMoreIsExpected(t *testing.T) {
	const (
		note = "Nothing new for this session. Another session of yours has not read what your human sent in "
		how  = "; that goes only to that session. If it may still be working, or this is not the work you continue, carry on. " +
			"If it ended (a new chat, /clear) and you continue its work, read the artifact (`cadenza open <id>`), then ask your human again in a new " +
			"artifact: `cadenza ask \"…\" --why \"…\" --if-yes \"…\" --if-no \"…\"`, and say in it that the earlier session ended before it read what they sent."
		one = idA + ` "Kế hoạch, \"bản 2\"; nháp"`
		two = idB + ` "Two"`
	)
	for name, c := range map[string]struct {
		was, is  string
		problems int
	}{
		"one more":                   {note + one + how, note + one + ", " + two + how, 0},
		"one more, named first":      {note + one + how, note + two + ", " + one + how, 0},
		"none before":                {"Nothing new from the owner. Carry on.", note + one + how, 0},
		"another one instead":        {note + one + how, note + two + how, 1},
		"one less":                   {note + one + ", " + two + how, note + one + how, 1},
		"the same one twice":         {note + one + how, note + one + ", " + one + how, 1},
		"one more, and that twice":   {note + one + how, note + one + ", " + two + ", " + two + how, 1},
		"one more, another title":    {note + one + how, note + idA + ` "Other", ` + two + how, 1},
		"one more, told to stop":     {note + one + how, note + one + ", " + two + "; stop", 1},
		"none before, told to stop":  {"Nothing new from the owner. Carry on.", note + one + "; stop", 1},
		"something else to do next":  {note + one + how, "Stop", 1},
		"told to stop, now a note":   {"Stop working on " + idA, note + one + ", " + two + how, 1},
		"told to stop without an id": {"Stop", note + one + how, 1},
		"an answer, now a note":      {"Use the answers below and carry on. The owner sent 2 answers.", note + one + how, 1},
	} {
		answer := func(s string) map[string][]byte {
			b, err := json.Marshal(obj{"next_step": s})
			if err != nil {
				t.Fatal(err)
			}
			return map[string][]byte{"an agent of mai s_aaaaaaaaaaaa /responses": b}
		}
		if _, open := compareAnswers(answer(c.was), answer(c.is)).sort(answerRules); len(open) != c.problems {
			t.Errorf("%s: %d problems, want %d", name, len(open), c.problems)
		}
	}
}

func TestOnlyReportsAboutTheAdminLoseTheirSender(t *testing.T) {
	const before = `{"reports":[{"id":"r_1","name":"Ann","email":"a@b.test","details":"spam","signature":"Ann B"}]}`
	for after, problems := range map[string]int{
		`{"id":"r_1","own":true,"name":"","email":"","details":""}`:                       0,
		`{"id":"r_1","name":"","email":"","details":""}`:                                  4,
		`{"id":"r_1","own":true,"name":"Bo","email":"","details":"","signature":"Ann B"}`: 1,
	} {
		d := compareAnswers(map[string][]byte{"owner /reports": []byte(before)}, map[string][]byte{"owner /reports": []byte(`{"reports":[` + after + `]}`)})
		d = slices.DeleteFunc(d, func(x difference) bool { return x.kind == newField }) // listed, no problem
		if _, open := d.sort(answerRules); len(open) != problems {
			t.Errorf("%s: problems %v, want %d", after, open, problems)
		}
	}
}

func TestReportsMayOnlyMoveToWhatIsLeftToDo(t *testing.T) {
	const received, disabled, rejected = `{"id":"r_1","status":"received","created_at":1}`, `{"id":"r_2","status":"disabled","created_at":2}`, `{"id":"r_3","status":"rejected","created_at":3}`
	const notice, newer = `{"id":"r_4","status":"received","reason":"copyright","created_at":0}`, `{"id":"r_5","status":"received","reason":"spam","created_at":5}`
	list := func(reports ...string) map[string][]byte {
		return map[string][]byte{"owner /reports": []byte(`{"reports":[` + strings.Join(reports, ",") + `]}`)}
	}
	same := strings.Replace(newer, `"created_at":5`, `"created_at":0`, 1)
	other := strings.Replace(same, "r_5", "r_6", 1)
	before, withNotice := list(rejected, disabled, received), list(newer, received, notice)
	for _, c := range []struct {
		before   map[string][]byte
		after    map[string][]byte
		release  string
		problems int
	}{
		{list(notice, same), list(same, notice), "v0.3.18", 1},
		{list(other, same), list(same, other), "v0.3.18", 1},
		{list(same, other), list(other, same), "v0.3.18", 0},
		{before, list(received, disabled, rejected), "v0.3.18", 0}, {before, list(received, disabled, rejected), "v0.3.19", 1},
		{before, list(received, rejected, disabled), "v0.3.18", 1}, {before, list(received, disabled), "v0.3.18", 1},
		{withNotice, list(notice, newer, received), "v0.3.18", 0}, {withNotice, list(received, newer, notice), "v0.3.18", 1},
	} {
		if _, open := compareAnswers(c.before, c.after).sort(from(c.release, answerRules)); len(open) != c.problems {
			t.Errorf("from %s, %s: problems %v, want %d", c.release, c.after, open, c.problems)
		}
	}
}

func TestAFileMayOnlyGetTheTypeItsNameSays(t *testing.T) {
	file := func(name, kind string) map[string][]byte {
		return map[string][]byte{"an agent of mai s_aaaaaaaaaaaa /artifacts/" + idA: []byte(`{"posts":[{"id":"p_1","attachments":[{"file":{"name":"` + name + `","type":"` + kind + `"}}]}]}`)}
	}
	for _, c := range []struct {
		name, was, is string
		problems      int
	}{
		{"ghi-chú-1.md", "application/octet-stream", "text/markdown", 0},
		{"bảng.csv", "application/octet-stream", "text/csv", 0},
		{"ghi-chú-1.md", "application/octet-stream", "text/csv", 1},
		{"ghi-chú-1.md", "application/octet-stream", "image/png", 1},
		{"ghi-chú-1.md", "text/plain", "text/markdown", 1},
		{"unknown.bin", "application/octet-stream", "text/plain", 1},
		{"unknown.bin", "application/octet-stream", "", 1},
	} {
		if _, open := compareAnswers(file(c.name, c.was), file(c.name, c.is)).sort(answerRules); len(open) != c.problems {
			t.Errorf("%s, %s to %s: %d problems, want %d", c.name, c.was, c.is, len(open), c.problems)
		}
	}
}

func TestTheReportShowsWhereLongTextsDiffer(t *testing.T) {
	same := strings.Repeat("ế", 200)
	s := group{difference: difference{where: "x", kind: changed, was: same + "một", is: same + "hai"}, count: 1}.String()
	if !strings.Contains(s, "một") || !strings.Contains(s, "hai") {
		t.Errorf("the changed words are missing: %s", s)
	}
}

func TestALongTextIsShownFromWhereItDiffers(t *testing.T) {
	same := strings.Repeat("ế", 200)
	was, is := fromWhereTheyDiffer(same+"một", same+"hai")
	if want := "…" + strings.Repeat("ế", 30); was != want+"một" || is != want+"hai" {
		t.Errorf("got %q and %q", was, is)
	}
	if was, is = fromWhereTheyDiffer("ab", "ac"); was != "ab" || is != "ac" {
		t.Errorf("short texts: got %q and %q", was, is)
	}
}

func TestWhatIsExpectedIsCountedForEverybodyTogether(t *testing.T) {
	d := differences{
		{where: "mai /devices last_used_at", kind: changed}, {where: "omar /devices last_used_at", kind: changed},
		{where: "mai /me name", kind: changed}, {where: "omar /me name", kind: changed},
	}
	expected, open := d.sort(answerRules)
	if len(expected) != 1 || expected[0].count != 2 || len(open) != 2 || open[0].where != "mai /me name" {
		t.Errorf("expected %+v, open %+v", expected, open)
	}
}

func TestWithoutPersonKeepsTheKindOfReader(t *testing.T) {
	for where, want := range map[string]string{
		"mai /me name": "a person /me name", "an agent of mai {id} /artifacts": "an agent /artifacts",
		"mai probing omar /threads/{id}": "reading somebody else's /threads/{id}", "anyone /version": "anyone /version", "copies.content": "copies.content",
	} {
		if got := withoutPerson(where); got != want {
			t.Errorf("%s: got %q, want %q", where, got, want)
		}
	}
}

func TestSortCountsEqualDifferencesAndKeepsTheReason(t *testing.T) {
	d := differences{
		{where: "copies.content", kind: changed, was: "text", is: "{}", row: row{"removed_at": int64(5)}},
		{where: "copies.content", kind: changed, was: "text", is: "{}", row: row{"removed_at": int64(6)}},
		{where: "copies.content", kind: changed, was: "text", is: "{}", row: row{"removed_at": nil}},
	}
	expected, open := d.sort(rowRules)
	if len(expected) != 1 || expected[0].count != 2 || expected[0].why == "" {
		t.Errorf("expected: %+v", expected)
	}
	if len(open) != 1 || open[0].count != 1 {
		t.Errorf("a copy that is still open lost its content and no problem was reported: %+v", open)
	}
}

func TestReportMakesUnexplainedDifferencesProblems(t *testing.T) {
	var progress strings.Builder
	r := newReport(&progress)
	r.differences(differences{{where: "a", kind: newField}, {where: "clock", kind: changed}}, []rule{{where: regexp.MustCompile("clock"), kind: changed, why: "a clock"}})
	if len(r.problems) != 0 || !strings.Contains(r.markdown("T"), "**No problem found.**") {
		t.Errorf("problems: %v", r.problems)
	}
	r.differences(differences{{where: "threads", kind: lost}, {where: "threads", kind: lost}}, nil)
	if len(r.problems) != 1 || !strings.Contains(r.markdown("T"), "**1 problems.**") || !strings.Contains(r.problems[0], "2 × threads lost") {
		t.Errorf("problems: %v", r.problems)
	}
}

func TestOnlyTheMakerMayEditAfterTheUpgrade(t *testing.T) {
	for body, want := range map[string]bool{
		`{"can_edit":true,"posts":[{"made_by":{"session_id":"s_a"}}]}`:  false,
		`{"can_edit":true,"posts":[{"made_by":{"session_id":"s_b"}}]}`:  true,
		`{"can_edit":true,"posts":[{"made_by":{"kind":"owner"}}]}`:      true,
		`{"can_edit":false,"posts":[{"made_by":{"session_id":"s_b"}}]}`: false,
		`{"posts":[{}]}`: false,
	} {
		if got := mayEditOthersWork([]byte(body), "s_a"); got != want {
			t.Errorf("%s: got %v, want %v", body, got, want)
		}
	}
}

func TestARuleHoldsOnlyForReleasesBeforeTheChange(t *testing.T) {
	for _, c := range []struct {
		d     difference
		rules []rule
		by    string // the release whose changelog announces it; empty: none does
	}{
		{difference{where: "copies.sent_by", kind: changed, was: "codex"}, rowRules, "v0.3.5"},
		{difference{where: "copy_recipients.opened_at", kind: changed, was: "5", is: "0"}, rowRules, "v0.3.5"},
		{difference{where: "mai /shared/{id} content author", kind: lost, was: "owner"}, answerRules, "v0.3.5"},
		{difference{where: "mai /shared/{id} content summary", kind: lost, was: "**x**"}, answerRules, "v0.3.5"},
		{difference{where: "mai /shared/{id} origin source", kind: changed, was: "https://a.test"}, answerRules, "v0.3.5"},
		{difference{where: "mai /library?who=shared page 1 items[] agent", kind: changed, was: "owner", row: row{"author": "shared"}}, answerRules, "v0.3.5"},
		{difference{where: "mai /reports reports[] name", kind: changed, was: "Ann", now: row{"own": true}}, answerRules, "v0.3.6"},
		{difference{where: "an agent of mai {id} /artifacts/{id} posts[] attachments[] file type", kind: changed, was: "application/octet-stream", is: "text/csv", row: row{"name": "a.csv"}}, answerRules, "v0.3.6"},
		{difference{where: "an agent of mai {id} /responses next_step", kind: changed, was: "Stop", is: "Nothing new for this session. Another session of yours has not read it"}, answerRules, ""},
		{difference{where: "mai /reports reports[] note", kind: lost, was: "spam", now: row{"own": true}}, answerRules, "v0.3.6"},
		{difference{where: "mai /reports reports[] note", kind: lost, was: "spam"}, answerRules, ""},
		{difference{where: "an agent of mai {id} /artifacts artifacts[] version", kind: changed, was: "1", is: "0"}, answerRules, "v0.3.6"},
		{difference{where: "an agent of mai {id} /artifacts artifacts[] version", kind: changed, was: "2", is: "1"}, answerRules, ""},
		{difference{where: "mai /templates templates", kind: changed, was: `[{"name":"plan"}]`, is: `[{"name":"plan"},{"name":"web-page"}]`}, answerRules, "v0.3.7"},
		{difference{where: "mai /templates templates", kind: changed, was: `[{"name":"plan"}]`, is: `[{"name":"web-page"}]`}, answerRules, ""},
		{difference{where: "threads.title_words", kind: changed, was: "日本語", is: "日本 本語"}, rowRules, "v0.3.8"},
		{difference{where: "threads.title_words", kind: changed, was: "lần 4", is: "lần 4 🚀"}, rowRules, "v0.3.8"},
		{difference{where: "threads.title_words", kind: changed, was: "kế hoạch", is: "kế"}, rowRules, ""},
		{difference{where: "threads.title_words", kind: changed, was: "kế", is: "kế hoạch"}, rowRules, ""},
		{difference{where: "settings", kind: gained, now: row{"key": "address_key"}}, rowRules, "v0.3.10"},
		{difference{where: "settings", kind: gained, now: row{"key": "another"}}, rowRules, ""},
		{difference{where: "settings.value", kind: changed, was: "a", is: "b", row: row{"key": "address_key"}}, killedRows, "v0.3.10"},
		{difference{where: "settings.value", kind: changed, was: "a", is: "b", row: row{"key": "address_key"}}, rowRules, ""},
		{difference{where: "settings.value", kind: changed, was: "a", is: "b", row: row{"key": "file_signing_seed"}}, killedRows, ""},
		{difference{where: "settings", kind: lost, row: row{"key": "address_key"}}, killedRows, ""},
		{difference{where: "settings.value", kind: changed, was: `{"armed_at":1}`, is: "{}", row: row{"key": "update_check_wait"}}, rowRules, "v9"}, // from any release
		{difference{where: "settings.value", kind: changed, was: `{"armed_at":1}`, is: `{"armed_at":2}`, row: row{"key": "update_check_wait"}}, rowRules, ""},
		{difference{where: "mai /templates templates[] use_for", kind: changed, was: "A plan.", is: "A plan. Ask with it."}, answerRules, "v0.3.16"},
		{difference{where: "mai /templates templates[] use_for", kind: changed, was: "A plan.", is: "A report."}, answerRules, ""},
		{difference{where: "mai /reports reports", kind: changed, was: oneOrder, is: "another", now: row{"reports": []any{map[string]any{"status": "received"}}}}, answerRules, "v0.3.19"},
		{difference{where: "mai /reports reports", kind: changed, was: oneOrder, is: "another"}, answerRules, ""},
		{difference{where: "mai /reports reports", kind: changed, was: "[]", is: "[1]"}, answerRules, ""},
		{difference{where: "mai /reports reports[]", kind: lost, was: "{}"}, answerRules, ""},
		{difference{where: "share_links.sender_name", kind: changed, is: "Mai"}, rowRules, "v0.3.27"},
		{difference{where: "share_invites.sender_name", kind: changed, is: "Mai"}, rowRules, "v0.3.27"},
		{difference{where: "share_links.sender_name", kind: changed, was: "Mai", is: "Lan"}, rowRules, ""},
		{difference{where: "drafts", kind: lost, was: "{}"}, rowRules, ""},
		{difference{where: "drafts.body", kind: changed, was: "a", is: "b"}, rowRules, ""},
		{difference{where: "posts", kind: gained, is: "{}"}, rowRules, ""},
	} {
		for _, release := range []string{"v0.3.4", "v0.3.5", "v0.3.6", "v0.3.10", "v0.3.18", "v0.3.19", "v0.3.26", "v0.3.27"} {
			want := 1
			if c.by != "" && older(release, c.by) {
				want = 0
			}
			if _, open := (differences{c.d}).sort(from(release, c.rules)); len(open) != want {
				t.Errorf("%s from %s: %d problems, want %d", c.d.where, release, len(open), want)
			}
		}
	}
}

func TestRowsAreFoundByTheKeyTheyHadBefore(t *testing.T) {
	draft := func(key []string, owner, body string) tables {
		r := row{"id": "d_1", "owner_id": owner, "body": body}
		return tables{"drafts": {key: key, columns: []string{"id", "owner_id", "body"}, rows: map[string]row{r.key(key): r}}}
	}
	before := draft([]string{"id"}, "o_1", "text")
	if d := compareRows(before, draft([]string{"owner_id", "id"}, "o_1", "text")); len(d) != 0 {
		t.Errorf("only the key changed, and it says %+v", d)
	}
	if d := compareRows(before, draft([]string{"owner_id", "id"}, "o_1", "other")); len(d) != 1 || d[0].where != "drafts.body" {
		t.Errorf("another text under another key: got %+v", d)
	}
}

// An agent's list may change its order once, to newest first; any other order is a problem.
func TestAnAgentsListMayOnlyBecomeNewestFirst(t *testing.T) {
	const asked = "an agent of mai s_1234567890 /threads"
	list := func(times ...int) map[string][]byte {
		var items []string
		for _, at := range times {
			items = append(items, fmt.Sprintf(`{"id":"t_%d","updated_at":%d}`, at, at))
		}
		return map[string][]byte{asked: []byte(`{"threads":[` + strings.Join(items, ",") + `]}`)}
	}
	for _, c := range []struct {
		now      []int
		release  string
		problems int
	}{{[]int{9, 7, 5}, "v0.3.6", 0}, {[]int{9, 5, 7}, "v0.3.6", 1}, {[]int{9, 7}, "v0.3.6", 1}, {[]int{9, 7, 5}, "v0.3.7", 1}} {
		if _, open := compareAnswers(list(7, 9, 5), list(c.now...)).sort(from(c.release, answerRules)); len(open) == 0 != (c.problems == 0) {
			t.Errorf("now %v, from %s: problems %v, want %d", c.now, c.release, open, c.problems)
		}
	}
}

// A list that ends after so many items may have either of two that were made in its last millisecond.
func TestAListMayBeCutBetweenItemsOfOneMillisecond(t *testing.T) {
	list := func(items string) map[string][]byte {
		return map[string][]byte{"mai /threads": []byte(`{"threads":[` + items + `]}`)}
	}
	was := list(`{"id":"a","updated_at":9},{"id":"b","updated_at":5}`)
	for items, problems := range map[string]int{
		`{"id":"a","updated_at":9},{"id":"c","updated_at":5}`: 0,
		`{"id":"a","updated_at":9},{"id":"c","updated_at":4}`: 2,
		`{"id":"a","updated_at":9}`:                           1,
		`{"id":"c","updated_at":9},{"id":"b","updated_at":5}`: 2,
	} {
		if d := compareAnswers(was, list(items)); len(d) != problems {
			t.Errorf("now %s: %v, want %d differences", items, d, problems)
		}
	}
}
