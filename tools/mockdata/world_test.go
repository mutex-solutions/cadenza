package main

import (
	"strings"
	"testing"
)

// Every built-in world passes the schema and its references resolve.
func TestBuiltInWorldsAreValid(t *testing.T) {
	names := worldNames()
	for _, want := range []string{"default", "dense", "empty"} {
		if !strings.Contains(" "+strings.Join(names, " ")+" ", " "+want+" ") {
			t.Errorf("worlds/%s.json is missing (have %v)", want, names)
		}
	}
	for _, n := range names {
		w, err := loadWorld(n)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		if w.Name != n {
			t.Errorf("worlds/%s.json is named %q", n, w.Name)
		}
	}
}

func TestSchemaRejectsBadWorlds(t *testing.T) {
	base := `"name":"x","description":"d","server":{},"owner":{"name":"O","handle":"o1"}`
	cases := map[string]string{
		"unknown field":     `{` + base + `,"colour":"red"}`,
		"missing owner":     `{"name":"x","description":"d","server":{}}`,
		"bad template":      `{` + base + `,"artifacts":[{"key":"a","session":"s","title":"T","template":"nope","rounds":[{}]}]}`,
		"no rounds":         `{` + base + `,"artifacts":[{"key":"a","session":"s","title":"T","rounds":[]}]}`,
		"bad file":          `{` + base + `,"uploads":[{"key":"u","files":["notes.exe"]}]}`,
		"machine rule only": `{` + base + `,"uploads":[{"key":"u","files":["a.pdf"],"readers":{"rule":"machine"}}]}`,
		"copy needs target": `{` + base + `,"copies":[{"artifact":"a"}]}`,
		"bad state":         `{` + base + `,"artifacts":[{"key":"a","session":"s","title":"T","rounds":[{}],"state":"gone"}]}`,
	}
	for name, raw := range cases {
		if err := validateSchema([]byte(raw)); err == nil {
			t.Errorf("%s: the schema accepted %s", name, raw)
		}
	}
	if err := validateSchema([]byte(`{` + base + `}`)); err != nil {
		t.Errorf("a minimal world: %v", err)
	}
}

func TestCheckFindsBrokenReferences(t *testing.T) {
	w := &World{
		Machines:  []Machine{{Key: "m", Name: "m"}},
		Sessions:  []Session{{Key: "s", Machine: "nope", Agent: "codex", Repo: "a/b"}},
		Artifacts: []Artifact{{Key: "a", Session: "s"}, {Key: "a", Session: "s"}},
		Copies:    []Copy{{Artifact: "zz", Host: "h"}},
		Members:   []Member{{Key: "mai"}},
	}
	err := w.check()
	if err == nil {
		t.Fatal("check passed a broken world")
	}
	for _, want := range []string{`no machine "nope"`, `artifact key "a" is used twice`, `no artifact "zz"`, `no host "h"`, "members need server.mode public"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("check error %q does not say %q", err, want)
		}
	}
}

func TestReadWorldByPathOrName(t *testing.T) {
	if _, err := readWorld("nowhere"); err == nil || !strings.Contains(err.Error(), "built in: ") {
		t.Errorf("unknown world: %v", err)
	}
	if _, err := readWorld("worlds/empty.json"); err != nil {
		t.Errorf("a path: %v", err)
	}
}

func TestExpandRepeats(t *testing.T) {
	got := expand([]Artifact{{Key: "a", Title: "Nightly #{n}", Repeat: 3}, {Key: "b", Title: "Once {n}"}})
	if len(got) != 4 {
		t.Fatalf("expand made %d artifacts", len(got))
	}
	if got[0].Key != "a-1" || got[2].Title != "Nightly #3" || got[2].Repeat != 0 || got[3].Key != "b" || got[3].Title != "Once 1" {
		t.Errorf("expand = %+v", got)
	}
}

// The dense world has hundreds of artifacts in every state.
func TestDenseWorldCoversEveryState(t *testing.T) {
	w, err := loadWorld("dense")
	if err != nil {
		t.Fatal(err)
	}
	arts := expand(w.Artifacts)
	if len(arts) < 200 {
		t.Errorf("dense has %d artifacts, want hundreds", len(arts))
	}
	states, templates := map[string]bool{}, map[string]bool{}
	for _, a := range arts {
		states[orDefault(a.State, "working")] = true
		templates[a.Template] = true
	}
	for _, s := range []string{"working", "done", "approved", "archived"} {
		if !states[s] {
			t.Errorf("dense has no %s artifact", s)
		}
	}
	if len(templates) < 16 { // 15 templates and plain files
		t.Errorf("dense covers %d templates", len(templates))
	}
}
