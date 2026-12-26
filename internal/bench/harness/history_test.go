// Version count must not turn one first-share scan into two reads per post.

package harness

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestFirstShareBatchesLongHistories(t *testing.T) {
	o := smallOptions(t)
	ctx := t.Context()
	s, err := open(ctx, o, o.Engines[0], "versions")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	a, ok := byName("first-share")
	if !ok {
		t.Fatal("no probe")
	}
	w := s.w
	before, err := profile(ctx, s.env, w, a, 1)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		id := w.fixtureFor(i).id
		for j := 3; j < 30; j++ {
			var out spec.ShowOutput
			_, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/posts", Token: w.probe.key, Body: w.postInput("Long history", id)}, &out)
			if err != nil {
				t.Fatal(err)
			}
			if out.ThreadID != id {
				t.Fatal("wrong thread")
			}
		}
	}
	after, err := profile(ctx, s.env, w, a, 1)
	if err != nil {
		t.Fatal(err)
	}
	if after.Queries > before.Queries {
		t.Errorf("first-share queries: 3 versions %.0f, 30 versions %.0f", before.Queries, after.Queries)
	}
}
