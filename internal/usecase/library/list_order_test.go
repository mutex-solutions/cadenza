package library_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What changed at the same moment stands in an agent's list as in the owner's
// library, also in the list that has the work of others among it.
func TestAnAgentsListHasTheLibrarysOrder(t *testing.T) {
	f := setup(t)
	var want []string
	for _, title := range []string{"One", "Two", "Three", "Four"} {
		out, err := f.Library.Show(ctx, f.a, library.ShowInput{NewThread: true, Title: title, RetryID: title, Attachments: note(title)})
		mustOK(t, err)
		want = append(want, out.ThreadID)
	}
	slices.Sort(want)
	slices.Reverse(want)
	for _, originals := range []bool{false, true} {
		a := f.a
		a.Originals = originals
		list, err := f.Library.Artifacts(ctx, a)
		mustOK(t, err)
		var got []string
		for _, e := range list.Artifacts {
			got = append(got, e.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("with the work of others %v: %v, want %v", originals, got, want)
		}
	}
}
