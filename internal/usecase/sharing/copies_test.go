package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A copy is frozen: it falls behind the original until Update copy, Keep in
// sync moves it on by itself, and removing it never touches the original.
func TestCopyUpdateSyncRemove(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	items := f.shared(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	f.publish(t, f.artifact)
	list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if list.Copies[0].Behind != 1 {
		t.Fatalf("behind %+v", list)
	}
	up, err := f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	must(t, err)
	got, err := f.Sharing.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	if up.Behind != 0 || up.Version != 2 || got.Content.Version != 2 {
		t.Fatalf("updated %+v %+v", up, got.Content)
	}

	on, err := f.Sharing.SetSync(ctx, f.ana, sent.ID, true)
	must(t, err)
	f.publish(t, f.artifact)
	n, err := f.Sharing.SyncDue(ctx)
	must(t, err)
	if on.Sync != sharingdomain.SyncAuto || n != 1 {
		t.Fatalf("kept in sync: %+v %d", on, n)
	}
	if n, _ := f.Sharing.SyncDue(ctx); n != 0 {
		t.Fatal("a copy in step is not pushed again")
	}

	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	if left := f.shared(t, f.bao); len(left) != 0 {
		t.Fatalf("taken back %+v", left)
	}
	if !hasEvent(t, f, f.bao, sharingdomain.EventCopyTakenBack) {
		t.Fatal("the person isn't told the copy was taken back")
	}
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	wantKind(t, err, kernel.KindConflict, "updating a removed copy")
	_, err = f.Sharing.UpdateCopy(ctx, f.bao, sent.ID)
	wantKind(t, err, kernel.KindNotFound, "another account's copy")
	if _, err := f.Library.ThreadView(ctx, f.ana, f.artifact); err != nil {
		t.Fatalf("the original: %v", err)
	}
}

// Turning Keep up to date on or off tells the owner's open apps: they say
// which links show an agent's next version by themselves.
func TestKeepUpToDateTellsTheOwnersApps(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	sub := f.Bus.Subscribe(4)
	defer sub.Close()
	for _, on := range []bool{true, false} {
		_, err := f.Sharing.SetSync(ctx, f.ana, sent.ID, on)
		must(t, err)
		select {
		case e := <-sub.C:
			if e.Kind != sharingdomain.EventCopyChanged || e.ThreadID != f.artifact || e.RefID != sent.ID {
				t.Fatalf("keep up to date %v: wrong event %+v", on, e)
			}
		default:
			t.Fatalf("keep up to date %v: no event", on)
		}
	}
}

func hasEvent(t *testing.T, f *fixture, who kernel.OwnerID, kind string) bool {
	t.Helper()
	evs, err := f.Store.Events().ListEvents(ctx, who, 0, 100)
	must(t, err)
	for _, e := range evs {
		if e.Kind == kind {
			return true
		}
	}
	return false
}

// Taking a copy back tells the person who had it in Shared with you; an
// update does not (the open /s/ page follows this event).
func TestTakingBackTellsTheRecipient(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	items := f.shared(t, f.bao)
	if len(items) != 1 {
		t.Fatalf("shared %+v", items)
	}
	_, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	takenBack := func() []string {
		evs, err := f.Store.Events().ListEvents(ctx, f.bao, 0, 100)
		must(t, err)
		var refs []string
		for _, e := range evs {
			if e.Kind == sharingdomain.EventCopyTakenBack {
				refs = append(refs, e.RefID)
			}
		}
		return refs
	}
	f.publish(t, f.artifact)
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	must(t, err)
	if got := takenBack(); len(got) != 0 {
		t.Fatalf("an update said the copy was taken back: %v", got)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	if got := takenBack(); len(got) != 1 || got[0] != items[0].ID {
		t.Fatalf("taken back events %v, want [%s]", got, items[0].ID)
	}
}
