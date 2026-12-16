package sharing_test

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// recordingRemote records the copies a server publishes to a share host.
type recordingRemote struct {
	created []sharing.IncomingCopy
}

func (r *recordingRemote) Upload(context.Context, sharing.Conn, []sharing.FileSource) error {
	return nil
}

func (r *recordingRemote) Create(_ context.Context, _ sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	r.created = append(r.created, in)
	return sharing.IncomingCopyOutput{ID: "c_remote", Link: "https://host.test/p/remote", State: sharingdomain.CopyPublic}, nil
}

func (r *recordingRemote) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, nil
}

func (r *recordingRemote) Remove(context.Context, sharing.Conn, string) error { return nil }

// Publishing freezes the version chosen when it was pressed, not whichever
// one arrived later; the latest stays the default, and a missing version is
// refused.
func TestPublishFreezesChosenVersion(t *testing.T) {
	f := setup(t)
	if _, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "second", ThreadID: f.artifact,
		RetryID: "round-2", Attachments: []library.AttachmentInput{{File: &f.file}}}); err != nil {
		t.Fatal(err)
	}
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)

	sent, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Version: 1})
	must(t, err)
	if sent.Version != 1 || sent.Behind != 1 || len(remote.created) != 1 ||
		remote.created[0].Content.Version != 1 || remote.created[0].Content.Summary != "**bold**" {
		t.Fatalf("version 1 copy %+v %+v", sent, remote.created)
	}
	latest, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if latest.Version != 2 || latest.Behind != 0 || len(remote.created) != 2 ||
		remote.created[1].Content.Version != 2 || remote.created[1].Content.Summary != "second" {
		t.Fatalf("latest copy %+v %+v", latest, remote.created)
	}
	if _, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Version: 9}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("missing version: %v", err)
	}
	if len(remote.created) != 2 {
		t.Fatalf("a refused version still published: %d copies", len(remote.created))
	}
}

// Keep in sync on an older version is refused: the next sync would replace
// it with the latest.
func TestOlderVersionCannotKeepInSync(t *testing.T) {
	f := setup(t)
	if _, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "second", ThreadID: f.artifact,
		RetryID: "round-2", Attachments: []library.AttachmentInput{{File: &f.file}}}); err != nil {
		t.Fatal(err)
	}
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Version: 1, Sync: true})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("older version with Keep in sync: %v", err)
	}
	if len(remote.created) != 0 {
		t.Fatalf("a refused sync still published %d copies", len(remote.created))
	}
	_, err = svc.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", HostID: h.ID, Version: 1, Sync: true})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("older send with Keep in sync: %v", err)
	}
	sent, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Version: 2, Sync: true})
	must(t, err)
	if sent.Version != 2 || sent.Sync != sharingdomain.SyncAuto {
		t.Fatalf("latest version with Keep in sync: %+v", sent)
	}
}

// Sending to a person freezes the chosen version too.
func TestSendFreezesChosenVersion(t *testing.T) {
	f := setup(t)
	if _, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "second", ThreadID: f.artifact,
		RetryID: "round-2", Attachments: []library.AttachmentInput{{File: &f.file}}}); err != nil {
		t.Fatal(err)
	}
	old, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", Version: 1})
	must(t, err)
	if old.Version != 1 || old.Behind != 1 {
		t.Fatalf("chosen send version %d behind %d", old.Version, old.Behind)
	}
	items := f.shared(t, f.bao)
	if _, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptAlways); err != nil {
		t.Fatal(err)
	}
	got, err := f.Sharing.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	if got.Content.Version != 1 || got.Content.Summary != "**bold**" {
		t.Fatalf("chosen send content %+v", got.Content)
	}
	f.Clock.Advance(time.Second)
	latest, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao"})
	must(t, err)
	if latest.Version != 2 || latest.Behind != 0 {
		t.Fatalf("default send version %d behind %d", latest.Version, latest.Behind)
	}
	next := f.shared(t, f.bao)
	if len(next) != 2 || next[0].Version != 2 {
		t.Fatalf("shared items %+v", next)
	}
	got, err = f.Sharing.SharedCopy(ctx, f.bao, next[0].ID)
	must(t, err)
	if got.Content.Version != 2 || got.Content.Summary != "second" {
		t.Fatalf("default send content %+v", got.Content)
	}
}

// A send through a share host reports how far behind the latest version it
// is, not zero because the frozen version was passed as latest.
func TestSendRemoteReportsBehind(t *testing.T) {
	f := setup(t)
	if _, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "second", ThreadID: f.artifact,
		RetryID: "round-2", Attachments: []library.AttachmentInput{{File: &f.file}}}); err != nil {
		t.Fatal(err)
	}
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	old, err := svc.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", HostID: h.ID, Version: 1})
	must(t, err)
	if old.Version != 1 || old.Behind != 1 {
		t.Fatalf("remote send version %d behind %d, want 1 behind 1", old.Version, old.Behind)
	}
	latest, err := svc.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", HostID: h.ID})
	must(t, err)
	if latest.Version != 2 || latest.Behind != 0 {
		t.Fatalf("remote latest send version %d behind %d", latest.Version, latest.Behind)
	}
}
