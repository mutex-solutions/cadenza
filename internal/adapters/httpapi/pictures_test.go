package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The picture choice starts at smaller, only the owner changes it, the
// owner's agents read it, and the server says it knows the choice.
func TestPicturesSettingOverHTTP(t *testing.T) {
	g := newGuarded(t)
	read := func(token string) bool {
		t.Helper()
		out := spec.Pictures{KeepSharp: true}
		g.mustCall(t, "GET", "/api/v1/pictures", token, nil, &out)
		return out.KeepSharp
	}
	if read(g.owner) || read(g.author) {
		t.Fatal("pictures are kept sharp before anyone chose so")
	}
	if code, _ := g.call(t, "POST", "/api/v1/pictures", g.author, spec.Pictures{KeepSharp: true}, nil); code < 400 || read(g.owner) {
		t.Fatalf("an agent changed the owner's choice: %d", code)
	}
	var saved spec.Pictures
	g.mustCall(t, "POST", "/api/v1/pictures", g.owner, spec.Pictures{KeepSharp: true}, &saved)
	if !saved.KeepSharp || !read(g.owner) || !read(g.author) {
		t.Fatalf("the choice did not hold: %+v", saved)
	}
	if code, _ := g.call(t, "GET", "/api/v1/pictures", "", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("without a sign-in: %d", code)
	}
	var v spec.Version
	g.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeaturePictures) {
		t.Fatalf("features: %v", v.Features)
	}
}
