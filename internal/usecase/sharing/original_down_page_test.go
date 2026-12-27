package sharing_test

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// After a takedown only the owner opens the artifact: its public page and its
// copy by link on this server close with it, each with its line, and nothing
// new goes out. A copy that was sent to a person stays with them.
func TestATakenDownArtifactHasNoPublicPage(t *testing.T) {
	f := setup(t)
	host, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	page, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, SendID: "send-one1"})
	must(t, err)
	link, err := f.Sharing.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: host.ID, SendID: "send-two2"})
	must(t, err)
	read, err := f.Sharing.AcceptCopyLink(ctx, f.chi, slugOf(link.Link), "")
	must(t, err)
	sent := f.send(t, "@bao")
	theirs := f.shared(t, f.bao)[0]
	_, err = f.Sharing.Decide(ctx, f.bao, theirs.ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	other := f.artifact
	f.artifact = f.publish(t, "")
	elsewhere, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, SendID: "send-oth3"})
	must(t, err)
	f.artifact = other

	f.adminCloses(t)
	told := f.told(t, f.chi, eventlogdomain.EventSharedChanged)
	must(t, f.Sharing.TellRemoved(ctx, f.ana, f.artifact+"/1/"+string(f.bao)))
	if n := f.told(t, f.chi, eventlogdomain.EventSharedChanged) - told; n != 1 {
		t.Errorf("who had the copy by link hears it %d times", n)
	}
	_, err = f.Sharing.PublicCopy(ctx, slugOf(page.Link))
	wantKind(t, err, kernel.KindNotFound, "the public page")
	_, err = f.Sharing.SharedCopy(ctx, f.chi, read.ID)
	wantKind(t, err, kernel.KindNotFound, "the copy by link")
	_, err = f.Sharing.AcceptCopyLink(ctx, f.bao, slugOf(link.Link), "")
	wantKind(t, err, kernel.KindNotFound, "the link of the copy")
	states := map[string]string{}
	for _, c := range copiesOf(t, f.Sharing, f) {
		states[c.ID] = c.State
	}
	if states[page.ID] != sharingdomain.CopyRemoved && states[page.ID] != "" || states[sent.ID] == "" || states[sent.ID] == sharingdomain.CopyRemoved {
		t.Errorf("the owner's list: %v", states)
	}
	if _, err := f.Sharing.SharedCopy(ctx, f.bao, theirs.ID); err != nil {
		t.Errorf("the copy sent to Bao: %v", err)
	}
	if _, err := f.Sharing.PublicCopy(ctx, slugOf(elsewhere.Link)); err != nil {
		t.Errorf("the page of another artifact: %v", err)
	}
	wants(t, "the trace", f.lastWords(t, 3), []string{"server taken_down", "server taken_down", "server taken_down"})

	_, err = f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, SendID: "send-new4"})
	wantKind(t, err, kernel.KindConflict, "a new public page")
	_, err = f.Sharing.CopyLink(ctx, f.ana, f.artifact, sharing.CopyLinkInput{HostID: host.ID, SendID: "send-new5"})
	wantKind(t, err, kernel.KindConflict, "a new copy by link")
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@chi"})
	wantKind(t, err, kernel.KindConflict, "a new copy")
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	wantKind(t, err, kernel.KindConflict, "an update of a copy")
}

// Keep up to date sends nothing more out of an artifact an admin took down.
func TestATakenDownArtifactIsNotKeptUpToDate(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", Sync: true})
	must(t, err)
	f.publish(t, f.artifact)
	f.adminCloses(t)
	n, err := f.Sharing.SyncDue(ctx)
	must(t, err)
	if c := copiesOf(t, f.Sharing, f)[0]; n != 0 || c.Version != 1 {
		t.Errorf("%d copies updated; Bao's is at version %d", n, c.Version)
	}
}

// closesWhileMade takes the artifact down between the source's answer and its
// record here.
type closesWhileMade struct {
	sharing.Remote
	close func()
}

func (c closesWhileMade) Create(ctx context.Context, conn sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	out, err := c.Remote.Create(ctx, conn, in)
	c.close()
	return out, err
}

// A page that was being made while an admin took the artifact down does not
// stay, on a server that keeps the sender's ids or an older one.
func TestAPageMadeDuringATakedownIsRemoved(t *testing.T) {
	for _, old := range []bool{false, true} {
		t.Run(fmt.Sprint("older ", old), func(t *testing.T) {
			f, _, w, host := twoServers(t)
			w.old = old
			svc := sharing.NewService(sharing.Deps{Store: f.Store.Sharing(), Artifacts: f.Library, Files: f.Files,
				Remote: closesWhileMade{w, func() { f.adminCloses(t) }}, Renderer: testkit.Markdown{}, Accounts: f.Accounts,
				Clock: f.Clock, Publisher: f.Bus, BaseURL: "https://home.test", AllowLoopback: true})
			if _, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID}); err == nil {
				t.Error("the owner is told that the page is there")
			}
			if list := copiesOf(t, svc, f); slices.ContainsFunc(list, func(c sharing.SentCopy) bool { return c.State != sharingdomain.CopyRemoved }) {
				t.Errorf("it is still listed: %+v", list)
			}
			if len(w.made) != 1 {
				t.Fatalf("%d copies were made, want 1", len(w.made))
			}
			for id := range w.made {
				if c, err := f.Store.Sharing().GetCopy(ctx, id); err == nil && c.RemovedAt == nil {
					t.Error("the page is still open")
				}
			}
		})
	}
}

// closesAfterLook takes the artifact down once somebody has read that it is
// not down.
type closesAfterLook struct {
	sharing.Store
	close func()
}

func (c *closesAfterLook) ArtifactDown(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	down, err := c.Store.ArtifactDown(ctx, owner, id)
	if f := c.close; f != nil {
		c.close = nil
		f()
	}
	return down, err
}

// An admin who closes the artifact after Give or Copy link looked at it, and
// before it is stored, still keeps everybody out.
func TestNobodyIsLetInDuringATakedown(t *testing.T) {
	f := setup(t)
	store := &closesAfterLook{f.Store.Sharing(), func() { f.adminCloses(t) }}
	sealer, err := sealed.New(bytes.Repeat([]byte{7}, sealed.KeySize))
	must(t, err)
	svc := sharing.NewService(sharing.Deps{Store: store, Artifacts: f.Library, Files: f.Files, Accounts: f.Accounts,
		Sealer: sealer, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL, Mailer: f.Mail})
	mails := f.mails()
	_, err = svc.Give(ctx, library.Caller{Account: f.ana}, f.artifact, sharing.GiveInput{To: "@bao", Role: librarydomain.RoleView})
	wantKind(t, err, kernel.KindConflict, "giving it")
	wants(t, "the list", f.listed(t), []string{})
	if f.mails() != mails {
		t.Error("an email went out")
	}

	f.artifact = f.publish(t, "")
	store.close = func() { f.adminCloses(t) }
	_, err = svc.MakeShareLink(ctx, f.ana, f.artifact, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"})
	wantKind(t, err, kernel.KindConflict, "a link to it")
	if links, err := f.Store.Sharing().ListShareLinks(ctx, f.ana, f.artifact); err != nil || len(links) != 0 {
		t.Errorf("links to it: %+v %v", links, err)
	}
}

// Always accept takes in what waits from the owner, but not an artifact an
// admin closed, by which nobody comes in: not by the emailed link either.
func TestAlwaysAcceptLeavesATakenDownArtifact(t *testing.T) {
	f := setup(t)
	closed := f.artifact
	f.gives(t, "@bao", librarydomain.RoleView)
	f.Sharing.FinishMail() // The notification must not arrive after the invitation read below.
	f.gives(t, "chi@example.com", librarydomain.RoleView)
	token := tokenIn(t, f.lastMail(t))
	f.adminCloses(t)
	f.artifact = f.publish(t, "")
	f.gives(t, "@bao", librarydomain.RoleView)
	f.decides(t, f.bao, sharingdomain.ShareAcceptAlways)
	wants(t, "the other one", f.reads(t, f.bao), librarydomain.RoleView)
	f.artifact = closed
	_, err := f.Sharing.ClaimInvite(ctx, f.chi, token)
	wantKind(t, err, kernel.KindNotFound, "the link in the email")
	wants(t, "the closed one", f.listed(t), []string{"@bao view invited", "chi@example.com view invited"})
}
