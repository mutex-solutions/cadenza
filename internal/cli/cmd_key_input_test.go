//go:build linux || darwin

package cli

import (
	"os"
	"strings"
	"testing"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What the agent writes to a command could be more to do than the card showed.
// So a command gets nothing from it, unless the card says so.
func TestKeyCommandGetsNoInputUnlessItWasAskedFor(t *testing.T) {
	const more = "test -n \"$TOKEN\" && echo more-to-do; exit 42\n"
	for _, c := range []struct {
		name  string
		add   []string
		code  int
		input bool
	}{
		{"not asked for", nil, 0, false},
		{"asked for", []string{"--input"}, 42, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, err := os.CreateTemp(t.TempDir(), "input")
			must(t, err)
			defer in.Close()
			_, err = in.WriteString(more)
			must(t, err)
			f, run, _ := keyRunnerWithInput(t, in)
			f.duration = w.QuarterHour
			again := func(args ...string) {
				t.Helper()
				_, err := in.Seek(0, 0)
				must(t, err)
				if got := run(c.code, args...); strings.Contains(got, "\nmore-to-do\n") != c.input {
					t.Errorf("%q", got)
				}
			}
			again(append(append([]string{"ask", "TOKEN", "--for", "15m", "--why", "deploy"}, c.add...), "--", "/bin/sh")...)
			again("run", "TOKEN", "--", "/bin/sh")
			f.Lock()
			defer f.Unlock()
			if f.plan.Input != c.input {
				t.Errorf("signed %t", f.plan.Input)
			}
			f.stop = true
		})
	}
}
