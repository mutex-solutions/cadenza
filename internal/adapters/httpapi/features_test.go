package httpapi_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Apps, and the permission rules in internal/e2e, learn from the version that posts can have pages and that
// agents can archive.
func TestTheServerNamesPagesAndAgentArchive(t *testing.T) {
	w := newWorld(t)
	var v spec.Version
	w.home.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	for _, name := range []string{spec.FeaturePages, spec.FeatureAgentArchive} {
		if !slices.Contains(v.Features, name) {
			t.Errorf("the version doesn't name %s: %v", name, v.Features)
		}
	}
}
