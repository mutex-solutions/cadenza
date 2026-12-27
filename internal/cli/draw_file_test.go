package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// draw takes its changes as a file and has no --data.
func TestDrawNamesTheFileThatIsNoJSON(t *testing.T) {
	f := newFakeAPI(t)
	file := filepath.Join(t.TempDir(), "mix.json")
	if err := os.WriteFile(file, []byte(`{"set":[{"id":"a1","x":80}]}`+"\n"+`{"remove":["b1"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r := f.run("", "draw", openID, "2", file)
	msg := r.errOut.String()
	if r.code != spec.ExitError || strings.Contains(msg, "--data") || !strings.Contains(msg, "mix.json") || !strings.Contains(msg, "one JSON object") || !strings.Contains(msg, "cadenza draw ID VERSION changes.json") {
		t.Errorf("exit %d: %s", r.code, msg)
	}
	r = f.run("", "draw", openID, "2", filepath.Join(t.TempDir(), "gone.json"))
	if msg = r.errOut.String(); r.code != spec.ExitError || strings.Contains(msg, "--data") || !strings.Contains(msg, "gone.json") {
		t.Errorf("a missing file: exit %d: %s", r.code, msg)
	}
}

// An agent that never saw a change of a drawing finds one that works where it
// looks: in the help, and in what a wrong one is answered with.
func TestDrawShowsHowAChangeIsWritten(t *testing.T) {
	f := newFakeAPI(t)
	if out := f.run("", "draw", "--help").out.String(); !strings.Contains(out, spec.DrawExample) || !strings.Contains(out, spec.DrawTypes) || !strings.Contains(out, "from and to") {
		t.Errorf("draw --help has no example: %s", out)
	}
	file := filepath.Join(t.TempDir(), "changes.json")
	for changes, want := range map[string]string{
		`{"add":{"id":"c","type":"ellipse"}}`: `"add" must be a list of shapes`,
		`{"remove":"old1"}`:                   `"remove" must be a list of ids`,
		`{"delete":["old1"]}`:                 `no "delete"; they take add, set and remove`,
		`[{"id":"c"}]`:                        "one JSON object with add, set or remove",
	} {
		if err := os.WriteFile(file, []byte(changes), 0o600); err != nil {
			t.Fatal(err)
		}
		r := f.run("", "draw", openID, "2", file)
		var out struct{ Error, Fix string }
		if err := json.Unmarshal(r.errOut.Bytes(), &out); err != nil || r.code != spec.ExitError || !strings.Contains(out.Error, want) || !strings.Contains(out.Fix, spec.DrawExample) || strings.Contains(out.Error, "Go ") {
			t.Errorf("%s: exit %d: %s", changes, r.code, r.errOut.String())
		}
	}
}

func TestTheDrawExamplesAndTypesAreAccepted(t *testing.T) {
	for example, shapes := range map[string]string{
		spec.DrawExample:      `{"id":"a1","type":"rectangle"},{"id":"old1","type":"ellipse"}`,
		spec.DrawExampleShort: `{"id":"a","type":"rectangle"},{"id":"b","type":"rectangle"},{"id":"d","type":"ellipse"}`,
	} {
		var in spec.DrawInput
		if err := json.Unmarshal([]byte(example), &in); err != nil {
			t.Fatal(err)
		}
		scene, err := drawing.Read([]byte(`{"type":"excalidraw","elements":[` + shapes + `]}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := scene.Apply(in.Add, in.Set, in.Remove); err != nil {
			t.Errorf("%s is refused: %v", example, err)
		}
	}
	for kind := range strings.SplitSeq(spec.DrawTypes, ", ") {
		scene, err := drawing.Read([]byte(`{"type":"excalidraw","elements":[]}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := scene.Apply([]map[string]any{{"id": "n", "type": kind}}, nil, nil); err != nil {
			t.Errorf("%s is no type: %v", kind, err)
		}
	}
}
