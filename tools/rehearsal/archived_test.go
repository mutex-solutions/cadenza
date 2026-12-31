package main

import (
	"strings"
	"testing"
)

func TestArchivedAgentEditUpgrade(t *testing.T) {
	const agent = "an agent of mai s_aaaaaaaaaaaa /artifacts/" + idA
	const old = `{"can_edit":true,"version":1}`
	const next = `{"can_edit":false,"version":1,"archived":true}`
	check := func(release, source, target, status, path, was, now, want string) {
		t.Helper()
		answers := func(version, body string) map[string][]byte {
			return map[string][]byte{"anyone /version": []byte(`{"server":"` + version + `"}`), path: []byte(body)}
		}
		b := before{seen: answers(source, was), rows: tables{"threads": {rows: map[string]row{idA: {"id": idA, "status": status}}}}}
		seen := answers(target, now)
		_, open := compareAnswers(b.seen, seen).sort(b.answerRulesFor(release, seen))
		var got []string
		for _, g := range open {
			if g.kind != newField {
				fields := strings.Fields(g.where)
				got = append(got, fields[len(fields)-1])
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s (%s) to %s, %s %s: %s -> %s: open %v, want %q", release, source, target, status, path, was, now, got, want)
		}
	}
	for _, v := range []string{"0.3.24", "0.3.25", "0.3.26", "0.3.27"} {
		check("v"+v, v, "v0.3.28", "archived", agent, old, next, "")
	}
	check("v0.3.9", "v0.3.9", "0.3.100", "archived", agent, old, next, "")
	check("v0.3.27", "0.3.27", "v0.4.0", "archived", agent, old, strings.Replace(next, ":1", ":2", 1), "version")
	for _, v := range []string{"", "dev", "v0.3", "v0.3.x", "v0.3.027", "v0.3.28", "v0.3.29", "v0.3.100", "v0.10.0", "v1.0.0"} {
		check(v, v, "v1.1.0", "archived", agent, old, next, "can_edit")
	}
	for _, v := range []string{"", "dev", "v0.3.27", "v0.3.9", "v0.3.28-rc1", "v0.3.28.1"} {
		check("v0.3.27", "0.3.27", v, "archived", agent, old, next, "can_edit")
	}
	check("v0.3.27", "0.3.28", "0.3.29", "archived", agent, old, next, "can_edit")
	check("", "0.3.27", "0.3.28", "archived", agent, old, next, "can_edit")
	for _, path := range []string{"mai /artifacts/" + idA, agent + "/access", agent + "?cursor=x", strings.Replace(agent, idA, idB, 1)} {
		check("v0.3.27", "0.3.27", "0.3.28", "archived", path, old, next, "can_edit")
	}
	check("v0.3.27", "0.3.27", "0.3.28", "archived", agent, `{"archived":false,"can_edit":true}`, `{"archived":true,"can_edit":false}`, "archived can_edit")
	for _, status := range []string{"active", ""} {
		check("v0.3.27", "0.3.27", "0.3.28", status, agent, old, next, "can_edit")
	}
	for _, body := range []string{`{"can_edit":false,"version":1}`, strings.Replace(next, "true", "false", 1), strings.Replace(next, "false", `"false"`, 1)} {
		check("v0.3.27", "0.3.27", "0.3.28", "archived", agent, old, body, "can_edit")
	}
	check("v0.3.27", "0.3.27", "0.3.28", "archived", agent, `{"can_edit":false}`, `{"can_edit":true,"archived":true}`, "can_edit")
}
