package httpapi

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Every change a signed-in person makes counts against a limit, or is named
// as one that doesn't. The list names nothing that isn't a call.
func TestUncountedNamesOnlySignedInWrites(t *testing.T) {
	writes := map[string]bool{}
	for _, e := range slices.Concat(spec.Endpoints, spec.KeyEndpoints) {
		if e.Method != http.MethodGet && (e.Auth == spec.AuthOwner || e.Auth == spec.AuthAny) {
			writes[e.Name] = true
		}
	}
	for name := range uncounted {
		if !writes[name] {
			t.Errorf("%s is not a change a signed-in person makes", name)
		}
	}
	for _, name := range []string{"artifact-rename", "star", "thread-status", "people-set", "synced-settings-merge", "add-reply", "key-helper-approve"} {
		if uncounted[name] || accountPerMinute[name] != 0 {
			t.Errorf("%s doesn't count as a small change", name)
		}
	}
	for _, name := range []string{"key-answer", "key-refuse", "key-stop", "key-done", "key-helper-block", "key-helper-nomatch", "key-helper-remove"} {
		if !uncounted[name] {
			t.Errorf("%s waits when the account's minute is used up", name)
		}
	}
}
