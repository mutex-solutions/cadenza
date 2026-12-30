//go:build linux || darwin

package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// After a failure the agent reads which well-known variables of its own the
// program didn't get, by name. The server hears nothing of them.
func TestKeyFailureNamesWhatTheProgramDidNotGet(t *testing.T) {
	f, run, _ := newKeyRunner(t)
	const value = "proxy.example"
	f.env = []string{"PATH=/usr/bin:/bin:/home/linuxbrew/.linuxbrew/bin", "HTTPS_PROXY=http://" + value, "no_proxy=" + value, "SSL_CERT_FILE=/work/" + value, "KUBECONFIG=/work/" + value, "UNKNOWN=" + value, "HTTP_PROXY="}
	const brew = " Its PATH has no folder of Homebrew: name a program there by its whole path.\n"
	sh := func(script string) []string { return []string{"--why", "read", "--", "/bin/sh", "-c", script} }
	check := func(what, got, line string) {
		t.Helper()
		if !strings.HasSuffix(got, "\n"+line) || strings.Count(got, "It ran without") != strings.Count(line, "It ran without") || strings.Contains(got, value) {
			t.Errorf("%s: %q, want the end %q", what, got, line)
		}
	}
	check("use", run(18, append([]string{"use", "TOKEN"}, sh("exit 18")...)...),
		"It ran without HTTPS_PROXY, no_proxy, SSL_CERT_FILE, KUBECONFIG. Add them with --env."+brew)
	check("a program that worked", run(0, append([]string{"use", "TOKEN"}, sh("echo fine")...)...), "fine\n")
	check("a program ended by a signal", run(143, append([]string{"use", "TOKEN"}, sh("echo gone; kill -TERM $$")...)...), "gone\n")
	f.Lock()
	f.duration = w.QuarterHour
	f.heard.Reset()
	f.Unlock()
	run(18, append([]string{"ask", "OTHER", "--for", "15m", "--env", "KUBECONFIG=/etc/own", "--env", "SSL_CERT_FILE=/etc/own"}, sh("exit 18")...)...)
	check("run", run(18, "run", "OTHER", "--", "/bin/sh", "-c", "exit 18"),
		"It ran without HTTPS_PROXY, no_proxy. Ask again with --env to add them."+brew)
	f.Lock()
	defer f.Unlock()
	for _, never := range []string{"PROXY", "no_proxy", "omebrew", value} {
		if f.heard.Len() == 0 || strings.Contains(f.heard.String(), never) {
			t.Errorf("the server heard %q", never)
		}
	}
	f.stop = true
}

// Whatever the line names can be added, and isn't there already.
func TestKeyNamesOnlyWhatCanBeAdded(t *testing.T) {
	for _, name := range oftenNeeded {
		if !w.VariableFits(name+"=/x") || len(launch.Carried([]string{name + "=/x"})) != 0 {
			t.Errorf("%s: refused, or every program gets it", name)
		}
	}
}

func TestKeyToolsAreNamedOnceAndNotWhereTheProgramIsTheirs(t *testing.T) {
	t.Setenv("PATH", "/opt/homebrew/bin:/opt/homebrew/sbin:/me/.local/share/mise/shims:/me/.nvm/versions/node/v26/bin:/usr/bin")
	if got := unsearched("/bin/sh"); !slices.Equal(got, []string{"Homebrew", "mise", "nvm"}) {
		t.Errorf("%q", got)
	}
	t.Setenv("PATH", "/me/.nvm/versions/node/v26/bin:/usr/bin")
	if got := unsearched("/me/.nvm/versions/node/v26/bin/node"); got != nil {
		t.Errorf("the program's own folder: %q", got)
	}
}
