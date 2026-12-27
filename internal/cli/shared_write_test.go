package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestSharedWrites(t *testing.T) {
	for _, tc := range []struct {
		path string
		args []string
		want string
	}{
		{"comments", []string{"comment", openID, "hello"}, `{"text":"hello"}`},
		{"note", []string{"note-save", openID, "2", "new"}, `{"base_version":2,"body":"new"}`},
	} {
		f := newFakeAPI(t)
		f.answer("GET /api/v1/version", spec.Version{Features: []string{spec.FeatureMemberAgents}})
		route := "POST /api/v1/shared-artifacts/" + openID + "/" + tc.path
		f.answer(route, map[string]any{"version": 3, "reply": "r_1"})
		if r := f.run("", tc.args...); r.code != 0 {
			t.Error(r.errOut.String())
			continue
		}
		var in map[string]any
		f.body(route, &in)
		if got, _ := json.Marshal(in); string(got) != tc.want {
			t.Error(string(got))
		}
	}
}

func TestAgentArtifactCommands(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Features: []string{spec.FeatureMemberAgents}})
	for _, cmd := range []string{"people", "trace"} {
		f.answer("GET /api/v1/artifacts/"+openID+"/"+cmd, json.RawMessage(`{"people":[{"handle":"ana"}],"lines":[{"action":"opened"}]}`))
		r := f.run("", cmd, openID)
		if r.code != 0 || !strings.Contains(r.out.String(), map[string]string{"people": "ana", "trace": "opened"}[cmd]) {
			t.Errorf("%s: %s %s", cmd, r.out.String(), r.errOut.String())
		}
	}
	f.answer("POST /api/v1/shared-artifacts/"+openID+"/comments", json.RawMessage(`{"reply":"r_1","mentions":[]}`))
	if r := f.run("", "comment", openID, "hello"); !strings.Contains(r.out.String(), `"mentions":[]`) {
		t.Error("lost comment mentions: " + r.out.String())
	}
	f.answer("POST /api/v1/posts", json.RawMessage(`{"thread":"t_1","post":"p_1","mentions":[{"handle":"ana","state":"invited"}]}`))
	if r := f.run("", "post", "--title", "plan", "--template", "note", "--data", `{"body":"@ana"}`); !strings.Contains(r.out.String(), "invited") {
		t.Errorf("lost post mentions: %s %s", r.out.String(), r.errOut.String())
	}
}

func TestTraceShowsCursor(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/artifacts/"+openID+"/trace", json.RawMessage(`{"lines":[{"action":"opened"}],"next":1234}`))
	if r := f.runText("trace", openID); !strings.Contains(r.out.String(), "1234") {
		t.Error("missing cursor: " + r.out.String())
	}
}

func TestAgentMentionNextSteps(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Features: []string{spec.FeatureMemberAgents}})
	f.answer("POST /api/v1/shared-artifacts/"+openID+"/comments", json.RawMessage(`{"reply":"r_1","mentions":[]}`))
	f.answer("POST /api/v1/posts", json.RawMessage(`{"thread":"t_1","post":"p_1","mentions":[{"handle":"ana","state":"needs_owner"}]}`))
	for _, args := range [][]string{{"comment", openID, "Check @ana"}, {"post", "--title", "plan", "--template", "note", "--data", `{"body":"@ana"}`}} {
		if r := f.run("", args...); r.code != 0 || !strings.Contains(r.out.String(), "Invite") {
			t.Errorf("%s: no Invite step: %s %s", args[0], r.out.String(), r.errOut.String())
		}
	}
}
