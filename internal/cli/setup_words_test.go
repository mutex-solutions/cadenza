package cli

import (
	"testing"
)

func TestSetupFixQuotesPaths(t *testing.T) {
	in := install{Dir: "/work/one's notes; $(draft)", Agent: "opencode"}
	p := placement{Path: in.Dir + "/plugin"}
	want := "move " + shellWord(p.Path) + " away, then cd " + shellWord(in.Dir) + " && cadenza setup --project --agent opencode"
	eq(t, "fix", fixCommand(in, p, statusForeign), want)
}
