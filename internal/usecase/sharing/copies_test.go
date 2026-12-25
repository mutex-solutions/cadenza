package sharing_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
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

// The person a copy was sent to learns its version and time, not which server
// it came from, the original's id there or who made it.
func TestASharedCopyDoesNotNameTheSendersServer(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	id := f.shared(t, f.bao)[0].ID
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	stored, err := f.Store.Sharing().GetCopy(ctx, id)
	must(t, err)
	if stored.Origin.Source == "" || stored.Origin.ArtifactID != f.artifact {
		t.Fatalf("the stored copy knows its original: %+v", stored.Origin)
	}
	got, err := f.Sharing.SharedCopy(ctx, f.bao, id)
	must(t, err)
	if want := (sharing.CopyOrigin{Version: 1, At: stored.Origin.At}); got.Origin != want || want.At == 0 {
		t.Fatalf("the recipient is told %+v, want %+v", got.Origin, want)
	}
}

// What a copy's page and its recipient's app are given is what they show:
// the rendered text, without the Markdown it was made from. The stored copy
// keeps the source, so it can be rendered again.
func TestACopyIsReadWithoutItsMarkdownSource(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Report", Summary: "summary-source",
		RetryID: kernel.NewID("r"), Attachments: []library.AttachmentInput{{Template: "data-report", Data: json.RawMessage(
			`{"headline":[{"label":"Signups","value":1240}],"findings":["finding-source"],"method":"method-source"}`)}}})
	must(t, err)
	f.sendOf(t, out.ThreadID, "@bao")
	id := f.shared(t, f.bao)[0].ID
	_, err = f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	stored, err := f.Store.Sharing().GetCopy(ctx, id)
	must(t, err)
	shared, err := f.Sharing.SharedCopy(ctx, f.bao, id)
	must(t, err)
	// Each text is stored as its source and its rendered copy.
	count := func(c sharing.CopyContent, text string) int {
		t.Helper()
		b, err := json.Marshal(c)
		must(t, err)
		return strings.Count(string(b), text)
	}
	for _, text := range []string{"summary-source", "finding-source", "method-source"} {
		if n := count(stored.Content, text); n < 2 {
			t.Fatalf("the stored copy holds %q %d times, want its source and its rendered copy", text, n)
		}
		for what, content := range map[string]sharing.CopyContent{"the page": f.Sharing.Readable(stored), "the recipient's app": shared.Content} {
			if n := count(content, text); n != 1 {
				t.Errorf("%s is given %q %d times, want only the rendered copy", what, text, n)
			}
			if b, _ := json.Marshal(content); strings.Contains(string(b), `"md"`) || !strings.Contains(string(b), `\u003cp\u003e`+text) {
				t.Errorf("%s is given %s", what, b)
			}
		}
	}
}
