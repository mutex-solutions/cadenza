package mcptools

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The local and the remote tool show one change that works, with an arrow
// between two shapes.
func TestDrawToolShowsAChange(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		res, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range res.Tools {
			if tool.Name == "draw" && (!strings.Contains(tool.Description, spec.DrawExampleShort) || !strings.Contains(spec.DrawExampleShort, `"from":"a","to":"b"`)) {
				t.Errorf("remote %v: %s", remote, tool.Description)
			}
		}
	}
}
