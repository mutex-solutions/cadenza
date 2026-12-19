package httpapi

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The human check guards only calls that need no sign-in: no signed-in
// call, agent, CLI or MCP tool ever needs a Turnstile token.
func TestHumanCheckGuardsOnlyPublicCalls(t *testing.T) {
	for name, action := range humanChecked {
		e, ok := spec.Lookup(name)
		if !ok || e.Auth != spec.AuthNone || e.Guard != spec.GuardPublic || action == "" {
			t.Errorf("%s (%q) is guarded but is not a public call: %+v", name, action, e)
		}
	}
	guarded := 0
	for _, e := range spec.Endpoints {
		if _, ok := humanChecked[e.Name]; ok {
			guarded++
		}
	}
	if guarded != len(humanChecked) {
		t.Fatalf("%d guarded calls found in the spec, %d listed", guarded, len(humanChecked))
	}
}
