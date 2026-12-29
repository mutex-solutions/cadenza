package cli

import (
	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"testing"
)

func TestSetupFixQuotesPaths(t *testing.T) {
	in := install{Dir: "/work/one's notes; $(draft)", Agent: "opencode"}
	p := placement{Path: in.Dir + "/plugin"}
	want := "move " + prepare.ShellQuote(p.Path) + " away, then cd " + prepare.ShellQuote(in.Dir) + " && cadenza setup --project --agent opencode"
	eq(t, "fix", fixCommand(in, p, statusForeign), want)
}
