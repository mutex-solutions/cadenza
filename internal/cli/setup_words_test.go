package cli

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
)

func TestSetupFixQuotesPaths(t *testing.T) {
	in := install{Dir: "/work/one's notes; $(draft)", Agent: "opencode"}
	p := placement{Path: in.Dir + "/plugin"}
	want := "move " + prepare.ShellQuote(p.Path) + " away, then cd " + prepare.ShellQuote(in.Dir) + " && cadenza setup --project --agent opencode"
	eq(t, "fix", fixCommand("linux", in, p, statusForeign), want)
}

// On Windows a path that a shell would read as more than a name is named in
// words, after the command, and never quoted into it.
func TestSetupFixNamesAPathNoShellTakes(t *testing.T) {
	in := install{Agent: "opencode"}
	for path, want := range map[string]string{
		`C:\my files\plugin.js`: `move "C:\my files\plugin.js" away, then cadenza setup --agent opencode`,
		`C:\a$(b)\plugin.js`:    `cadenza setup --agent opencode (first move the file that is in its place somewhere else: C:\a$(b)\plugin.js)`,
	} {
		eq(t, path, fixCommand("windows", in, placement{Path: path}, statusForeign), want)
	}
	in.Dir = `C:\a%b%`
	if fix := fixCommand("windows", in, placement{Path: in.Dir + `\plugin.js`}, statusForeign); strings.Contains(fix, `"`) || strings.Contains(fix, "cd ") {
		t.Errorf("in a project: %s", fix)
	}
}
