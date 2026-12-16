package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A host key is shown once, found by its secret alone, and stops working
// when removed (T11).
func TestHostKeys(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	if k.Owner != f.ana || k.ID != out.ID {
		t.Fatalf("key %+v", k)
	}
	list, err := f.Sharing.HostKeys(ctx, f.ana)
	must(t, err)
	if len(list.Keys) != 1 || list.Keys[0].Label != "Home" || list.Keys[0].LastUsedAt == 0 {
		t.Fatalf("keys %+v", list)
	}
	must(t, f.Sharing.RemoveHostKey(ctx, f.ana, out.ID))
	_, err = f.Sharing.AuthenticateHostKey(ctx, out.Key)
	wantKind(t, err, kernel.KindUnauthorized, "a removed key")
}

// Suspending an account stops its host keys and takes its public pages
// offline at once; lifting the suspension brings the pages back.
func TestSuspensionStopsHostKeysAndPages(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.bao, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	c := &sharing.Copy{ID: "c_susp", Owner: f.bao, Slug: "susp-slug", Audience: sharingdomain.AudiencePublic,
		Content:   sharing.CopyContent{Title: "Plan", Kind: "post", Author: "Bao", Version: 1, Post: library.PostView{Attachments: []library.AttachmentView{}}},
		Origin:    sharing.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1},
		CreatedAt: f.Clock.Now(), UpdatedAt: f.Clock.Now()}
	must(t, f.Store.Sharing().CreateCopy(ctx, c))
	if _, err := f.Sharing.PublicCopy(ctx, c.Slug); err != nil {
		t.Fatal(err)
	}
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{Suspended: true, Reason: "spam"}))
	_, err = f.Sharing.AuthenticateHostKey(ctx, out.Key)
	wantKind(t, err, kernel.KindForbidden, "a suspended account's host key")
	_, err = f.Sharing.IncomingUpload(ctx, k, []media.FileRef{f.file})
	wantKind(t, err, kernel.KindForbidden, "incoming upload for a suspended account")
	_, err = f.Sharing.Receive(ctx, k, incoming(sharingdomain.AudiencePublic, "", f.file))
	wantKind(t, err, kernel.KindForbidden, "incoming copy for a suspended account")
	_, err = f.Sharing.PublicCopy(ctx, c.Slug)
	wantKind(t, err, kernel.KindNotFound, "a suspended account's public page")
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{}))
	if _, err := f.Sharing.PublicCopy(ctx, c.Slug); err != nil {
		t.Fatalf("the page comes back after the suspension is lifted: %v", err)
	}
}
