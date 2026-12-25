package sharing_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A server in Local mode holds no public copies: it serves none at /p/, even
// one made while it was Public, and refuses new ones and new host keys,
// however its own address reaches it.
func TestLocalModeHoldsNoPublicCopies(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	_, agent := e.Session(t, e.Machine(t, "vm"), "s1")
	file := e.UploadAs(t, agent, "a.png", media.TypePNG, []byte("pixels"))
	art, err := e.Library.Show(ctx, agent, library.ShowInput{Title: "Plan", Summary: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &file}}})
	must(t, err)
	h, err := e.Sharing.PublishHere(ctx, ana)
	must(t, err)
	pub, err := e.Sharing.Publish(ctx, ana, art.ThreadID, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	_, slug, _ := strings.Cut(pub.Link, "/p/")
	_, err = e.Sharing.PublicCopy(ctx, slug)
	must(t, err)

	_, err = e.Accounts.SetMode(ctx, ana, account.ModeLocal)
	must(t, err)
	_, err = e.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "a public page in Local mode")
	_, err = e.Sharing.Publish(ctx, ana, art.ThreadID, sharing.PublishInput{HostID: h.ID})
	wantKind(t, err, kernel.KindConflict, "a public copy on itself in Local mode")
	_, err = e.Sharing.AddHostKey(ctx, ana, "another server")
	wantKind(t, err, kernel.KindConflict, "a host key in Local mode")
}

// sourceNames asks a server in this process how a key's account appears.
type sourceNames struct {
	to  *sharing.Service
	err error
}

func (n sourceNames) SourceHandle(ctx context.Context, c sharing.Conn) (sharing.SourceHandle, error) {
	if n.err != nil {
		return sharing.SourceHandle{}, n.err
	}
	k, err := n.to.AuthenticateHostKey(ctx, c.Key)
	if err != nil {
		return sharing.SourceHandle{}, err
	}
	return n.to.IncomingHandle(ctx, k)
}

// atHome is a server in Local mode that sends through f's, where bao and chi
// have accounts, with its owner and an artifact of theirs.
func atHome(t *testing.T, f *fixture) (home *sharing.Service, me kernel.OwnerID, art string, host sharing.ShareHost, names *sourceNames) {
	t.Helper()
	e := testkit.New(t)
	me, _ = e.Owner(t)
	d, err := e.Library.SaveDraft(ctx, me, library.DraftInput{Title: "Work", Body: "text"})
	must(t, err)
	out, err := e.Library.PublishDraft(ctx, me, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	names = &sourceNames{to: f.Sharing}
	home = sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files, Remote: &across{to: f.Sharing},
		NameReader: names, Renderer: testkit.Markdown{}, Mailer: e.Mail, Accounts: e.Accounts, Clock: e.Clock, Publisher: e.Bus,
		BaseURL: "https://home.test", AllowLoopback: true})
	mai := f.joins(t, "mai@x.vn", "")
	key, err := f.Sharing.AddHostKey(ctx, mai, "Home")
	must(t, err)
	host, err = home.AddHost(ctx, me, sharing.ShareHostInput{Name: "Team", URL: teamURL, Key: key.Key})
	must(t, err)
	return home, me, out.ArtifactID, host, names
}

// A send through a source shows, and makes live, the handle you have there.
func TestLocalModeSendsAsTheSourcesHandle(t *testing.T) {
	f := setup(t)
	home, me, art, host, names := atHome(t, f)
	there, err := home.HostHandle(ctx, me, host.ID)
	must(t, err)
	if there.Handle != "" || there.Suggested != "mai" || there.SuggestedFrom != "email" || there.Server == "" {
		t.Fatalf("the source's handle %+v", there)
	}
	_, err = home.Send(ctx, me, art, sharing.SendInput{To: "@bao", HostID: host.ID, As: "chi"})
	if !kernel.HasReason(err, kernel.ReasonHandleNotFree) || len(f.shared(t, f.bao)) != 0 {
		t.Fatalf("sent as somebody else's handle: %v", err)
	}
	_, err = home.Send(ctx, me, art, sharing.SendInput{To: "@bao", HostID: host.ID, As: "mai.tran"})
	must(t, err)
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].From.Handle != "mai.tran" {
		t.Fatalf("bao sees %+v", got)
	}
	there, err = home.HostHandle(ctx, me, host.ID)
	must(t, err)
	if there.Handle != "mai.tran" || there.Suggested != "" {
		t.Fatalf("after the send %+v", there)
	}
	// A source from before answers 404: the app then shows no handle.
	names.err = kernel.NotFound("no such route")
	if there, err = home.HostHandle(ctx, me, host.ID); err != nil || there != (sharing.SourceHandle{Server: "team.test"}) {
		t.Fatalf("an old source: %+v, %v", there, err)
	}
}

// On your own computer nobody has a handle, and nobody is offered.
func TestLocalModeHasNoHandles(t *testing.T) {
	f := setup(t)
	home, me, _, _, _ := atHome(t, f)
	p, err := home.People(ctx, me)
	must(t, err)
	if p.Handle != "" || p.Suggested != "" || p.AskHandle || p.PeopleField != "" {
		t.Fatalf("Local mode has names: %+v", p.Names)
	}
	found, err := home.FindPeople(ctx, me, "bao")
	must(t, err)
	if len(found.People) != 0 {
		t.Fatalf("Local mode offers %+v", found.People)
	}
}

// An app or server that says no handle sends as the one kept at the source.
func TestASendFromAnOldServerMakesTheKeptHandleLive(t *testing.T) {
	f := setup(t)
	home, me, art, host, _ := atHome(t, f)
	_, err := home.Send(ctx, me, art, sharing.SendInput{To: "@bao", HostID: host.ID})
	must(t, err)
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].From.Handle != "mai" {
		t.Fatalf("bao sees %+v", got)
	}
}
