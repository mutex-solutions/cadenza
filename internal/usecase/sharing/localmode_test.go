package sharing_test

import (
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
