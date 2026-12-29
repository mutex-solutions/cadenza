package sharing_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An account whose suspension has committed accepts nothing by link, also
// before the service has read of it.
func TestASuspendedAccountAcceptsNoLink(t *testing.T) {
	p := hereOnly(t)
	copied := p.link(t, sharing.CopyLinkInput{})
	link, err := p.Sharing.MakeShareLink(ctx, p.ana, p.artifact, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"})
	must(t, err)
	now := p.Clock.Now()
	_, err = p.Store.Account().SetSuspended(ctx, p.bao, &now)
	must(t, err)
	p.refused(t, p.bao, copied.Link, kernel.KindForbidden, "", "a copy by link")
	_, err = p.Sharing.AcceptShareLink(ctx, p.bao, slugOf(link.Address), "")
	wantKind(t, err, kernel.KindForbidden, "a share link")
	_, err = p.Store.Account().SetSuspended(ctx, p.bao, nil)
	must(t, err)
	p.accept(t, p.bao, copied.Link)
	_, err = p.Sharing.AcceptShareLink(ctx, p.bao, slugOf(link.Address), "")
	must(t, err)
}

// Nor does it answer, or read, what waits for it or what it accepted before.
func TestASuspendedAccountReadsNoCopy(t *testing.T) {
	f := setup(t)
	accepted := f.sharedFor(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, accepted, sharingdomain.ShareAcceptOnce)
	must(t, err)
	f.sendOf(t, f.artifact, "@bao")
	waits := ""
	for _, it := range f.shared(t, f.bao) {
		if it.State == sharingdomain.ShareRequest {
			waits = it.ID
		}
	}
	f.gives(t, "@bao", librarydomain.RoleView)
	artifact := f.artifact
	f.artifact = f.publish(t, "")
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	token := tokenIn(t, f.lastMail(t))
	now := f.Clock.Now()
	suspend := func(at *time.Time) {
		t.Helper()
		_, err := f.Store.Account().SetSuspended(ctx, f.bao, at)
		must(t, err)
	}
	suspend(&now)
	for what, try := range map[string]func() error{
		"accept once": func() error { _, err := f.Sharing.Decide(ctx, f.bao, waits, sharingdomain.ShareAcceptOnce); return err },
		"accept always": func() error {
			_, err := f.Sharing.Decide(ctx, f.bao, waits, sharingdomain.ShareAcceptAlways)
			return err
		},
		"show the title": func() error { _, err := f.Sharing.SharedTitle(ctx, f.bao, waits); return err },
		"read":           func() error { _, err := f.Sharing.SharedCopy(ctx, f.bao, accepted); return err },
		"a file":         func() error { _, err := f.Sharing.SharedFile(ctx, f.bao, accepted, f.file.SHA256); return err },
	} {
		wantKind(t, try(), kernel.KindNotFound, what)
	}
	if left := f.shared(t, f.bao); len(left) != 0 {
		t.Errorf("the list of a suspended account: %+v", left)
	}
	_, err = f.Sharing.ClaimInvite(ctx, f.bao, token)
	wantKind(t, err, kernel.KindForbidden, "collect")
	_, err = f.Sharing.Decide(ctx, f.bao, artifact, sharingdomain.ShareAcceptOnce)
	wantKind(t, err, kernel.KindNotFound, "an artifact")
	suspend(nil)
	if _, err := f.Sharing.SharedCopy(ctx, f.bao, accepted); err != nil {
		t.Errorf("once the suspension ended: %v", err)
	}
	if _, err := f.Sharing.Decide(ctx, f.bao, waits, sharingdomain.ShareAcceptOnce); err != nil {
		t.Errorf("accepting once the suspension ended: %v", err)
	}
}
