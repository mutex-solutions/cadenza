// Access probes must do the same work across library sizes and benchmark phases.
package harness

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestRenameProbeNamesStayUniqueAcrossPhases(t *testing.T) {
	a, _ := byName("machine-rename")
	w := &World{}
	seen := map[string]bool{}
	for _, ids := range [][]string{{"a", "b"}, {"b", "c", "a"}} {
		w.queue = ids
		for i := range len(ids) + 1 {
			name := a.Call(w, i).Body.(spec.RenameMachineInput).Name
			if seen[name] {
				t.Fatalf("reused name %q after renaming or reordering machines", name)
			}
			seen[name] = true
		}
	}
}

func TestSessionKeyProbeAlwaysRekeysTheWarmSession(t *testing.T) {
	a, _ := byName("session-key")
	w := &World{machines: []string{"a", "b", "c"}}
	warm := a.Call(w, 0)
	for i := 1; i <= len(w.machines); i++ {
		call := a.Call(w, i)
		if call.Token != warm.Token || call.Body != warm.Body {
			t.Fatalf("sample %d would create a session instead of rekeying it", i)
		}
		bg := a.background(w, i)
		if bg.Token == warm.Token && bg.Body == warm.Body {
			t.Fatal("background load can rekey the measured session")
		}
	}
}
