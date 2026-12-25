package main

import (
	"fmt"
	"regexp"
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

func TestAnAgentHearingOfItsOtherSessionIsExpected(t *testing.T) {
	for is, problems := range map[string]int{"Nothing new for this session. Another session of yours has not read it": 0, "Stop": 1} {
		d := compareAnswers(map[string][]byte{"an agent of mai s_aaaaaaaaaaaa /responses": []byte(`{"next_step":"Nothing new from the owner. Carry on."}`)},
			map[string][]byte{"an agent of mai s_aaaaaaaaaaaa /responses": []byte(`{"next_step":"` + is + `"}`)})
		if _, open := d.sort(answerRules); len(open) != problems {
			t.Errorf("%s: %d problems, want %d", is, len(open), problems)
		}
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

func TestOnlyCopiesMayForgetTheirMaker(t *testing.T) {
	library := func(author, agent string) map[string][]byte {
		return map[string][]byte{"mai /library?who=shared page 1": []byte(`{"items":[{"id":"` + idA + `","author":"` + author + `","agent":"` + agent + `"}]}`)}
	}
	copyOf := func(more string) map[string][]byte {
		return map[string][]byte{"mai /shared/c_aaaaaaaaaaaa": []byte(`{"content":{"title":"x"` + more + `}}`)}
	}
	origin := func(source, id string, version int) map[string][]byte {
		return map[string][]byte{"mai /shared/c_aaaaaaaaaaaa": []byte(fmt.Sprintf(`{"origin":{"source":%q,"artifact_id":%q,"version":%d}}`, source, id, version))}
	}
	cases := []struct {
		name     string
		d        differences
		rules    []rule
		problems int
	}{
		{"a copy in the library", compareAnswers(library("shared", "owner"), library("shared", "")), answerRules, 0},
		{"a copy that names another agent", compareAnswers(library("shared", "owner"), library("shared", "codex")), answerRules, 1},
		{"your own work", compareAnswers(library("agents", "codex"), library("agents", "")), answerRules, 1},
		{"an open copy", compareAnswers(copyOf(`,"author":"owner"`), copyOf("")), answerRules, 0},
		{"an open copy without its Markdown", compareAnswers(copyOf(`,"summary":"**x**","post":{"summary":"**x**"}`), copyOf(`,"post":{}`)), answerRules, 0},
		{"an open copy that lost its title", compareAnswers(copyOf(""), map[string][]byte{"mai /shared/c_aaaaaaaaaaaa": []byte(`{"content":{}}`)}), answerRules, 1},
		{"an open copy without the sender's server", compareAnswers(origin("https://a.test", "t_1", 2), origin("", "", 2)), answerRules, 0},
		{"an open copy that names another server", compareAnswers(origin("https://a.test", "t_1", 2), origin("https://b.test", "t_1", 2)), answerRules, 1},
		{"an open copy with another version", compareAnswers(origin("https://a.test", "t_1", 2), origin("", "", 3)), answerRules, 1},
		{"a stored copy", differences{{where: "copies.sent_by", kind: changed, was: "codex"}}, rowRules, 0},
		{"a stored copy that names another agent", differences{{where: "copies.sent_by", kind: changed, was: "codex", is: "claude"}}, rowRules, 1},
	}
	for _, c := range cases {
		if _, open := c.d.sort(c.rules); len(open) != c.problems {
			t.Errorf("%s: problems %v, want %d", c.name, open, c.problems)
		}
	}
}
