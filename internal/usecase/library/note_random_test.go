package library_test

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Random runs of two devices saving, an agent reading and posting, pauses,
// late saves and versions put back, in any order. After every step: a text the server took is
// a version or the text now, unless a save was made from it; a late save
// changes nothing; and an agent version is taken only when every version
// since the one it was made from is that agent's own, and no text waits.
func TestNoLetterIsLostInAnyOrder(t *testing.T) {
	for seed := int64(1); seed <= 12; seed++ {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			r := newRandomRun(t, rand.New(rand.NewSource(seed))) //nolint:gosec // a repeatable run, not a secret
			for i := range 120 {
				r.step(t, i)
			}
		})
	}
}

// device is an editor: the revision the server last confirmed to it.
type device struct{ rev int64 }

type randomRun struct {
	*notes
	rng  *rand.Rand
	devs []*device
	// owed are the texts that must be a version or the text now.
	owed map[string]bool
	// agentBase and agentRead are the version and text the agent last opened.
	agentBase int
	agentRead string
	next      int
	// count is how many versions there are; others is the last one the agent did not make.
	count, others int
	// took: the step's agent version was taken.
	took bool
}

func newRandomRun(t *testing.T, rng *rand.Rand) *randomRun {
	n := setupNotes(t)
	n.typed(t, "Note", "start")
	n.rest(t, library.KeepAfter)
	n.allowEdit(t, n.ed)
	return &randomRun{notes: n, rng: rng, devs: []*device{{rev: n.rev}, {rev: n.rev}}, owed: map[string]bool{"start": true}, count: 1, others: 1}
}

func (r *randomRun) fresh(who string) string {
	r.next++
	return fmt.Sprintf("%s-%d", who, r.next)
}

func (r *randomRun) now(t *testing.T) library.DraftView {
	t.Helper()
	d, err := r.Library.Draft(ctx, r.owner, r.draft)
	mustOK(t, err)
	return d
}

func (r *randomRun) step(t *testing.T, i int) {
	before := r.now(t)
	what := ""
	switch op := r.rng.Intn(11); {
	case op < 4:
		what = r.deviceSaves(t, before)
	case op < 6:
		what = r.agentReads(t, before)
	case op < 8:
		what = r.agentPosts(t, before)
	case op < 9:
		d := time.Duration(r.rng.Intn(400)) * time.Second
		what = fmt.Sprint("pause ", d)
		r.rest(t, d)
	case op < 10:
		what = r.putsBack(t, before)
	default:
		what = "keep now"
		_, err := r.Library.PublishDraft(ctx, r.owner, library.PublishDraftInput{ID: r.draft, Revision: before.Revision, Keep: true})
		mustOK(t, err)
	}
	after, versions := r.now(t), r.texts(t)
	if len(versions) > r.count && !r.took {
		r.others = len(versions)
	}
	r.count, r.took = len(versions), false
	for text := range r.owed {
		if text != after.Body && !slices.Contains(versions, text) {
			t.Fatalf("step %d, %s: %q is neither a version nor the text now", i, what, text)
		}
	}
	if !after.Dirty && !slices.Contains(versions, after.Body) {
		t.Fatalf("step %d, %s: the draft says nothing waits, but %q is no version", i, what, after.Body)
	}
}

// deviceSaves: one of the two devices saves new text made from the revision
// it knows. When that is not the draft's, it is refused and reads the draft.
func (r *randomRun) deviceSaves(t *testing.T, before library.DraftView) string {
	dev, text := r.devs[r.rng.Intn(2)], r.fresh("typed")
	what := fmt.Sprintf("save %q from revision %d", text, dev.rev)
	out, err := r.save("Note", text, dev.rev)
	switch {
	case err == nil:
		if dev.rev != before.Revision {
			t.Fatalf("%s: taken although the draft was at revision %d", what, before.Revision)
		}
		delete(r.owed, before.Body) // the save was made from it
		r.owed[text] = true
		dev.rev = out.Revision
	case kernel.Is(err, kernel.KindConflict):
		if dev.rev == before.Revision {
			t.Fatalf("%s: refused although nothing came in between: %v", what, err)
		}
		after := r.now(t)
		if after.Body != before.Body || after.Revision != before.Revision {
			t.Fatalf("%s: a refused save changed the text now", what)
		}
		dev.rev = after.Revision
	default:
		t.Fatalf("%s: %v", what, err)
	}
	return what
}

// putsBack: the owner puts an earlier version back, from a page that shows
// every version but not the text that waits.
func (r *randomRun) putsBack(t *testing.T, before library.DraftView) string {
	versions := r.texts(t)
	if len(versions) < 2 {
		return "nothing to put back"
	}
	n := 1 + r.rng.Intn(len(versions)-1)
	what := fmt.Sprint("put back version ", n)
	_, err := r.Library.PutBack(ctx, r.owner, r.art, library.PutBackInput{Version: n, BaseVersion: len(versions)})
	switch {
	case before.Dirty && !kernel.Is(err, kernel.KindConflict):
		t.Fatalf("%s: %q waited and the owner didn't hear of it: %v", what, before.Body, err)
	case !before.Dirty && err != nil:
		t.Fatalf("%s: %v", what, err)
	case !before.Dirty && r.now(t).Body != versions[n-1]:
		t.Fatalf("%s: the text now is %q, want %q", what, r.now(t).Body, versions[n-1])
	}
	return what
}

func (r *randomRun) agentReads(t *testing.T, before library.DraftView) string {
	got, err := r.Library.ReadArtifact(ctx, r.ed, r.art, "")
	mustOK(t, err)
	r.agentBase, r.agentRead = got.Version, got.Posts[0].Summary
	if r.agentRead != before.Body {
		t.Fatalf("the agent read %q, the text now was %q", r.agentRead, before.Body)
	}
	return "agent reads"
}

// agentPosts: the agent posts what it made from its last read. It is taken
// exactly when nobody else made a version since that read and no text waits:
// its own versions may follow each other.
func (r *randomRun) agentPosts(t *testing.T, before library.DraftView) string {
	text := r.fresh("agent")
	// A version put back may repeat the text the agent read: it is newer all the same.
	seen := !before.Dirty && r.agentBase >= r.others
	what := fmt.Sprintf("agent posts %q from version %d", text, r.agentBase)
	_, err := r.Library.Show(ctx, r.ed, library.ShowInput{Title: "Note", ThreadID: r.art, RetryID: text, BaseVersion: r.agentBase, Attachments: note(text)})
	switch {
	case err == nil && !seen:
		t.Fatalf("%s: taken, but the agent had read %q and the text now was %q", what, r.agentRead, before.Body)
	case err == nil:
		r.owed[text], r.took = true, true
	case !kernel.Is(err, kernel.KindConflict) || seen:
		t.Fatalf("%s: refused, read %q, text now %q: %v", what, r.agentRead, before.Body, err)
	}
	return what
}
