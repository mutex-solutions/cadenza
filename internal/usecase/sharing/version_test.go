package sharing_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// recordingRemote records the copies a server publishes to a share host.
type recordingRemote struct {
	created []sharing.IncomingCopy
	files   []sharing.FileSource
}

func (r *recordingRemote) Upload(_ context.Context, _ sharing.Conn, files []sharing.FileSource) (bool, error) {
	r.files = append(r.files, files...)
	return false, nil
}

func (r *recordingRemote) Create(_ context.Context, _ sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	r.created = append(r.created, in)
	return sharing.IncomingCopyOutput{ID: "c_remote", Link: "https://host.test/p/remote", State: sharingdomain.CopyPublic}, nil
}

func (r *recordingRemote) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, nil
}

func (r *recordingRemote) Remove(context.Context, sharing.Conn, string) error { return nil }

// failingLatestService fails LatestVersion on demand, for the error path
// check before a remote copy leaves.
type failingLatestService struct {
	*library.Service
	fail bool
}

func (a *failingLatestService) LatestVersion(ctx context.Context, owner kernel.OwnerID, id string) (int, error) {
	if a.fail {
		return 0, kernel.Unavailable("original is unreachable")
	}
	return a.Service.LatestVersion(ctx, owner, id)
}

func sharingServiceWith(f *fixture, remote sharing.Remote, artifacts sharing.Artifacts) *sharing.Service {
	return sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: artifacts, Files: f.Files, Remote: remote,
		Renderer: testkit.Markdown{}, Mailer: f.Mail, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus,
		BaseURL: f.BaseURL, Invites: sharingdomain.InviteRules{}, AllowLoopback: true})
}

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

// Keep up to date on an older version is refused: the next sync would replace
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
		t.Fatalf("older version with Keep up to date: %v", err)
	}
	if len(remote.created) != 0 {
		t.Fatalf("a refused sync still published %d copies", len(remote.created))
	}
	_, err = svc.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", HostID: h.ID, Version: 1, Sync: true})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("older send with Keep up to date: %v", err)
	}
	sent, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, Version: 2, Sync: true})
	must(t, err)
	if sent.Version != 2 || sent.Sync != sharingdomain.SyncAuto {
		t.Fatalf("latest version with Keep up to date: %+v", sent)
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
	if got.Content.Version != 1 || got.Content.Post.SummaryHTML != "<p>**bold**</p>" {
		t.Fatalf("chosen send content %+v", got.Content)
	}
	f.Clock.Advance(time.Second)
	must(t, f.Sharing.Always(ctx, f.chi, string(f.ana), true))
	latest, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@chi"})
	must(t, err)
	if latest.Version != 2 || latest.Behind != 0 {
		t.Fatalf("default send version %d behind %d", latest.Version, latest.Behind)
	}
	next := f.shared(t, f.chi)
	if len(next) != 1 || next[0].Version != 2 {
		t.Fatalf("shared items %+v", next)
	}
	got, err = f.Sharing.SharedCopy(ctx, f.chi, next[0].ID)
	must(t, err)
	if got.Content.Version != 2 || got.Content.Post.SummaryHTML != "<p>second</p>" {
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
	latest, err := svc.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@chi", HostID: h.ID})
	must(t, err)
	if latest.Version != 2 || latest.Behind != 0 {
		t.Fatalf("remote latest send version %d behind %d", latest.Version, latest.Behind)
	}
}

// A transient LatestVersion error happens before a remote copy is made, so
// a retry cannot publish a second copy.
func TestLatestVersionFailureDoesNotCreateCopy(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	art := &failingLatestService{Service: f.Library, fail: true}
	svc := sharingServiceWith(f, remote, art)
	if _, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID}); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("publish with latest down: %v", err)
	}
	if _, err := svc.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", HostID: h.ID}); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("remote send with latest down: %v", err)
	}
	if len(remote.created) != 0 {
		t.Fatalf("a failed latest lookup still created %d remote copies", len(remote.created))
	}
	art.fail = false
	sent, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if sent.Version != 1 || len(remote.created) != 1 {
		t.Fatalf("retry after recovery: %+v, %d copies", sent, len(remote.created))
	}
}

// Turning on Keep up to date for a behind copy updates it to the latest first,
// so the next sync cannot silently replace a chosen older round.
func TestSetSyncUpdatesBehindCopy(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	items := f.shared(t, f.bao)
	if _, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptAlways); err != nil {
		t.Fatal(err)
	}
	f.publish(t, f.artifact)
	on, err := f.Sharing.SetSync(ctx, f.ana, sent.ID, true)
	must(t, err)
	if on.Version != 2 || on.Behind != 0 || on.Sync != sharingdomain.SyncAuto {
		t.Fatalf("sync on behind copy: %+v", on)
	}
	got, err := f.Sharing.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	if got.Content.Version != 2 {
		t.Fatalf("held copy stayed at version %d", got.Content.Version)
	}
}

// Publishing a renamed canvas uses its current thread title, not the
// title recorded on its old post.
func TestPublishRenamedCanvasUsesCurrentTitle(t *testing.T) {
	f := setup(t)
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Secret codename", Body: "one"})
	must(t, err)
	canvas, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	if err := f.Library.Rename(ctx, f.ana, canvas.ArtifactID, "Public name"); err != nil {
		t.Fatal(err)
	}
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	svc := testService(f, f.Store.Sharing(), remote)
	sent, err := svc.Publish(ctx, f.ana, canvas.ArtifactID, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if sent.Title != "Public name" || len(remote.created) != 1 || remote.created[0].Content.Title != "Public name" {
		t.Fatalf("renamed publish %+v %+v", sent, remote.created)
	}
}

// A host fetches each file under the name the version gives it, though the
// owner's record of the same bytes has an earlier one.
func TestPublishNamesFilesAsTheVersionDoes(t *testing.T) {
	f := setup(t)
	f.file.Name = "layout.png"
	artifact := f.publish(t, "")
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	remote := &recordingRemote{}
	_, err = testService(f, f.Store.Sharing(), remote).Publish(ctx, f.ana, artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if len(remote.files) != 1 || !strings.HasSuffix(remote.files[0].URL, "/layout.png") {
		t.Fatalf("files %+v", remote.files)
	}
}
