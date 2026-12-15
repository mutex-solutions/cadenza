package storetest

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// testDeleteRaces races deleting a canvas against publishing its next
// version and against saving a draft of it. Whichever comes first, nothing
// may outlive the delete: no version published after it, no draft left
// (Fable's review of #49). On Postgres they really run side by side.
func testDeleteRaces(t *testing.T, s Store) {
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	del := func(id string) error { return lib.Delete(ctx, owner, id) }
	save := func(id string) error {
		_, err := lib.SaveDraft(ctx, owner, spec.DraftInput{ArtifactID: id, Title: "Next", Body: "v2"})
		return err
	}
	since, err := s.Events().LatestSeq(ctx, owner)
	must(t, err)
	ids := raceDeletes(t, s, func(id string) error { return publishDraft(lib, id) }, del)
	ids = append(ids, raceDeletes(t, s, save, del)...)
	published, deleted := eventSeqs(t, s, since)
	for _, id := range ids {
		if p, ok := published[id]; ok && p > deleted[id] {
			t.Fatalf("%s: a version was published after the delete", id)
		}
		if _, err := s.Library().ArtifactDraft(ctx, owner, id); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("%s: a draft outlived its canvas: %v", id, err)
		}
	}
}

// raceDeletes races act against del on racePairs fresh canvases; act may
// find the canvas gone. It returns the canvases.
func raceDeletes(t *testing.T, s Store, act, del func(id string) error) []string {
	t.Helper()
	ids := make([]string, racePairs)
	for i := range ids {
		ids[i] = ownerCanvas(t, s, fmt.Sprintf("Doomed %d", i)).ID
	}
	errs := make([]error, raceCalls)
	raceSides(func(p int) { errs[2*p] = act(ids[p]) }, func(p int) { errs[2*p+1] = del(ids[p]) })
	for i, err := range errs {
		foundGone := i%2 == 0 && kernel.Is(err, kernel.KindNotFound) // act came after the delete
		if err != nil && !foundGone {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	return ids
}

// eventSeqs are the numbers of each artifact's published and deleted
// events after since.
func eventSeqs(t *testing.T, s Store, since int64) (published, deleted map[string]int64) {
	t.Helper()
	evs, err := s.Events().ListEvents(ctx, owner, since, 100000)
	must(t, err)
	published, deleted = map[string]int64{}, map[string]int64{}
	for _, e := range evs {
		switch e.Kind {
		case spec.EventArtifactPublished:
			published[e.ThreadID] = e.Seq
		case spec.EventArtifactDeleted:
			deleted[e.ThreadID] = e.Seq
		}
	}
	return published, deleted
}
