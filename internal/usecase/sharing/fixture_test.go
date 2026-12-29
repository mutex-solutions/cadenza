package sharing_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var ctx = context.Background()

// fixture is one Public server: Ana owns it and her agent made an
// artifact; Bao and Chi are people on it.
type fixture struct {
	*testkit.Env
	ana, bao, chi kernel.OwnerID
	agent         library.Actor
	artifact      string
	file          media.FileRef
}

func setup(t *testing.T) *fixture {
	t.Helper()
	t.Parallel()
	return setupOn(t, testkit.New(t))
}

func setupOn(t *testing.T, e *testkit.Env) *fixture {
	t.Helper()
	ana, _ := e.Public(t)
	e.Handle(t, ana, "ana")
	f := &fixture{Env: e, ana: ana}
	f.bao, _ = e.Person(t, "bao")
	f.chi, _ = e.Person(t, "chi")
	_, f.agent = e.Session(t, e.Machine(t, "vm"), "session-1")
	f.file = e.UploadAs(t, f.agent, "a.png", media.TypePNG, []byte("pixels"))
	f.artifact = f.publish(t, "")
	return f
}

// publish posts a version of the agent's artifact (a new one for "").
func (f *fixture) publish(t *testing.T, thread string) string {
	t.Helper()
	out, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "**bold**", ThreadID: thread,
		RetryID: kernel.NewID("r"), Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	return out.ThreadID
}

func (f *fixture) send(t *testing.T, to string) sharing.SentCopy {
	t.Helper()
	return f.sendOf(t, f.artifact, to)
}

// sendOf sends one of Ana's artifacts: a person holds one copy of each.
func (f *fixture) sendOf(t *testing.T, artifact, to string) sharing.SentCopy {
	t.Helper()
	out, err := f.Sharing.Send(ctx, f.ana, artifact, sharing.SendInput{To: to})
	must(t, err)
	f.Sharing.FinishMail()
	return out
}

// mails is how many emails went out about something shared, those behind an
// answer too.
func (f *fixture) mails() int {
	f.Sharing.FinishMail()
	return f.Mail.Count()
}

// shared is what a person sees in Shared with you.
func (f *fixture) shared(t *testing.T, who kernel.OwnerID) []sharing.SharedItem {
	t.Helper()
	out, err := f.Sharing.Shared(ctx, who, "")
	must(t, err)
	return out.Items
}

// sharedFor sends who another of Ana's artifacts by handle and returns its
// id in their list.
func (f *fixture) sharedFor(t *testing.T, who kernel.OwnerID) string {
	t.Helper()
	p, err := f.Store.Sharing().GetProfile(ctx, who)
	must(t, err)
	f.sendOf(t, f.publish(t, ""), "@"+p.Handle)
	return f.shared(t, who)[0].ID
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantKind(t *testing.T, err error, k kernel.Kind, what string) {
	t.Helper()
	if !kernel.Is(err, k) {
		t.Fatalf("%s: %v, want %s", what, err, k)
	}
}

// kernelFix is the fix text of an error.
func kernelFix(err error) string {
	var e *kernel.Error
	if errors.As(err, &e) {
		return e.Fix
	}
	return ""
}

func TestFairUseOffAllowsMoreCopiesAndInvites(t *testing.T) {
	f := setupOn(t, testkit.Internal(t))
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	p := published{fixture: f, svc: f.Sharing, host: h.ID}
	page := p.make(t, sharing.PublishInput{})
	for range 61 {
		p.make(t, sharing.PublishInput{})
	}
	for range 62 {
		p.tell(t, page.ID, "@bao")
	}
	for i := range 61 {
		f.send(t, fmt.Sprintf("p%d@else.example", i))
	}
	list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if list.Left != nil {
		t.Errorf("still limited: %+v", list.Left)
	}
}
