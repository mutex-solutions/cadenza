package httpapi_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An app asks again after a lost answer only where the server knows a send by
// its id.
func TestTheServerNamesSendOnce(t *testing.T) {
	w := newWorld(t)
	var v spec.Version
	w.home.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeatureSendOnce) {
		t.Errorf("the version doesn't name it: %v", v.Features)
	}
}
