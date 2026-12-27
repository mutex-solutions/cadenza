package library_test

// Bringing back what the owner archived: it is as it was, for every app that
// says "active", also older ones.

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// howItIs is what bringing back must restore.
type howItIs struct {
	Status, Summary string
	Updated         int64
	Unread          bool
}

func (f *fixture) howItIs(t *testing.T, id string) howItIs {
	t.Helper()
	th, err := f.Store.Library().GetThread(ctx, f.owner, id)
	must(t, err)
	return howItIs{th.Status, th.Summary, kernel.Millis(th.UpdatedAt), th.Unread()}
}

func TestUndoneArchiveIsAsItWas(t *testing.T) {
	f := setup(t)
	active, unread, ready, approved := f.post(t, "Active"), f.post(t, "Unread"), f.post(t, "Ready"), f.post(t, "Approved")
	f.Clock.Advance(time.Minute)
	for _, id := range []string{ready, approved} {
		_, err := f.Library.Done(ctx, f.a, id, "All green.")
		must(t, err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, approved)
	must(t, err)
	must(t, f.Library.SetThreadStatus(ctx, f.owner, approved, library.ThreadStatusInput{Status: librarydomain.ThreadApproved, PostID: v.Posts[0].ID}))
	f.Clock.Advance(time.Minute)
	must(t, f.Library.MarkRead(ctx, f.owner, active))
	for name, id := range map[string]string{"active": active, "unread": unread, "ready": ready, "approved": approved} {
		was := f.howItIs(t, id)
		for _, times := range []int{1, 2} { // a retried request archives twice
			for range times {
				f.Clock.Advance(time.Hour)
				f.setStatus(t, id, librarydomain.ThreadArchived)
			}
			f.Clock.Advance(time.Hour)
			f.setStatus(t, id, librarydomain.ThreadActive)
			if now := f.howItIs(t, id); now != was {
				t.Errorf("%s, archived %d times: brought back as %+v, it was %+v", name, times, now, was)
			}
		}
	}
}

// What an agent archived comes back at its old place too, also when the owner
// archived it once more.
func TestRestoredAgentArchiveIsAsItWas(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Old")
	was := f.howItIs(t, id)
	for _, owners := range []bool{false, true} {
		f.Clock.Advance(time.Hour)
		must(t, f.Library.Archive(ctx, f.a, id))
		if owners {
			f.Clock.Advance(time.Hour)
			f.setStatus(t, id, librarydomain.ThreadArchived)
		}
		f.Clock.Advance(time.Hour)
		f.setStatus(t, id, librarydomain.ThreadActive)
		if now := f.howItIs(t, id); now != was {
			t.Errorf("the owner archived it too: %v; brought back as %+v, it was %+v", owners, now, was)
		}
	}
}

// What you did to it in Archived stays: reading it, and a change.
func TestUndoneArchiveKeepsWhatHappenedMeanwhile(t *testing.T) {
	f := setup(t)
	read := f.post(t, "Read there")
	was := f.howItIs(t, read)
	f.Clock.Advance(time.Hour)
	f.setStatus(t, read, librarydomain.ThreadArchived)
	f.Clock.Advance(time.Hour)
	must(t, f.Library.MarkRead(ctx, f.owner, read))
	f.setStatus(t, read, librarydomain.ThreadActive)
	was.Unread = false
	if now := f.howItIs(t, read); now != was {
		t.Errorf("read in Archived: %+v, want %+v", now, was)
	}
	renamed := f.canvas(t, "Plan", "body").ArtifactID
	f.setStatus(t, renamed, librarydomain.ThreadArchived)
	f.Clock.Advance(time.Hour)
	must(t, f.Library.Rename(ctx, f.owner, renamed, "Plan B"))
	at := kernel.Millis(f.Clock.Now())
	f.Clock.Advance(time.Hour)
	f.setStatus(t, renamed, librarydomain.ThreadActive)
	if now := f.howItIs(t, renamed); now.Updated != at || now.Unread {
		t.Errorf("renamed in Archived at %d: %+v", at, now)
	}
}
