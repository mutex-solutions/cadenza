package main

import (
	"encoding/json"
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

func TestWhatAnEarlierUpgradeExplainedIsAProblemNow(t *testing.T) {
	for _, c := range []struct {
		d     difference
		rules []rule
	}{
		{difference{where: "copies.sent_by", kind: changed, was: "codex"}, rowRules},
		{difference{where: "copy_recipients.opened_at", kind: changed, was: "5", is: "0"}, rowRules},
		{difference{where: "mai /shared/{id} content author", kind: lost, was: "owner"}, answerRules},
		{difference{where: "mai /shared/{id} content summary", kind: lost, was: "**x**"}, answerRules},
		{difference{where: "mai /shared/{id} origin source", kind: changed, was: "https://a.test"}, answerRules},
		{difference{where: "mai /library?who=shared page 1 items[] agent", kind: changed, was: "owner", row: row{"author": "shared"}}, answerRules},
		{difference{where: "an agent of mai {id} /responses next_step", kind: changed, was: "Stop", is: "Nothing new for this session. Another session of yours has not read it"}, answerRules},
	} {
		if _, open := (differences{c.d}).sort(c.rules); len(open) != 1 {
			t.Errorf("%s: a rule still allows it", c.d.where)
		}
	}
}
