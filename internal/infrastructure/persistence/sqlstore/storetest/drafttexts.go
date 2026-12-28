package storetest

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The texts of new drafts come a few at a time, each once, and none of a
// published canvas or of somebody else.
func testNewDraftTexts(t *testing.T, s Store) {
	r := s.Library()
	add := func(o kernel.OwnerID, id, artifact string) {
		must(t, r.CreateDraft(ctx, &library.Draft{ID: id, Owner: o, ArtifactID: artifact, Title: "T " + id, Body: "B " + id, CreatedAt: t0, UpdatedAt: t0, Revision: 1}))
	}
	var want []string
	for _, i := range []int{4, 1, 3, 0, 2} {
		add(owner, fmt.Sprint("d_", i), "")
	}
	for i := range 5 {
		want = append(want, fmt.Sprintf("d_%d T d_%d B d_%d", i, i, i))
	}
	add(owner, "d_1b", "t_published")
	add("o_someone_else", "d_2b", "")
	var got []string
	after := ""
	for {
		ds, err := r.ListNewDraftTexts(ctx, owner, after, 2)
		must(t, err)
		if len(ds) == 0 {
			break
		}
		if len(ds) > 2 {
			t.Fatalf("%d drafts, want at most 2", len(ds))
		}
		for _, d := range ds {
			got, after = append(got, d.ID+" "+d.Title+" "+d.Body), d.ID
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
