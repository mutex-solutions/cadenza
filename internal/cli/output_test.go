package cli

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestWithWarnings(t *testing.T) {
	out := spec.ShowOutput{URL: "https://x/t/1"}
	if v, err := withWarnings(out, nil); err != nil || !reflect.DeepEqual(v, any(out)) {
		t.Fatalf("no warnings: want the value unchanged, got %v, %v", v, err)
	}
	v, err := withWarnings(out, []string{"a.png: resized"})
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(map[string]any)
	if !ok || m["url"] != "https://x/t/1" || len(m["warnings"].([]string)) != 1 {
		t.Fatalf("want the object with warnings added, got %#v", v)
	}
	for _, notObject := range []any{[]int{1}, "text", nil} {
		if _, err := withWarnings(notObject, []string{"w"}); err == nil || !strings.Contains(err.Error(), "would be lost") {
			t.Errorf("%#v: want an error rather than dropping the warning, got %v", notObject, err)
		}
	}
	if _, err := withWarnings(make(chan int), []string{"w"}); err == nil {
		t.Error("an unencodable value must be an error")
	}
}

type fakeCleaner struct{ err error }

func (f fakeCleaner) Cleanup() error { return f.err }

func TestRemoveTempReportsFailure(t *testing.T) {
	var stderr bytes.Buffer
	removeTemp(&stderr, fakeCleaner{})
	if stderr.Len() != 0 {
		t.Fatalf("a clean removal prints nothing, got %q", stderr.String())
	}
	removeTemp(&stderr, fakeCleaner{err: errors.New("permission denied")})
	if got := stderr.String(); got != "cadenza: could not remove temporary files: permission denied\n" {
		t.Fatalf("stderr = %q", got)
	}
}

// A secret left in a file is told on stderr to a person and in "warnings" to
// an agent.
func TestPostWarnsAboutSecretsLeftInAFile(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("app.log", []byte("token used: ghp_"+strings.Repeat("Ab1", 12)+"\n"))
	const want = "app.log: found 1 secret-looking value(s) (github-token)"
	got, _ := w.mustRun("post", "--title", "Log", "app.log")["warnings"].([]any)
	if len(got) != 1 || !strings.Contains(got[0].(string), want) {
		t.Fatalf("warnings %q", got)
	}
	w.stderr.Reset()
	var stdout bytes.Buffer
	a := w.app(&stdout)
	a.JSON = false
	if code := a.Run([]string{"post", "--title", "Log", "app.log"}); code != 0 {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	if !strings.Contains(w.stderr.String(), "cadenza: warning: "+want) || strings.Contains(w.stderr.String(), "app.log: app.log") || strings.Contains(stdout.String(), want) {
		t.Fatalf("stdout %q\nstderr %q", stdout.String(), w.stderr.String())
	}
}
