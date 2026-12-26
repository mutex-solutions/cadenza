package cli

import (
	"encoding/json"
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
