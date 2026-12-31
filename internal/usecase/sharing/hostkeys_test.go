package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A host key is shown once, found by its secret alone, and stops working
// when removed.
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

// A server that publishes here is renamed by the account it publishes to;
// its key keeps working.
func TestRenameHostKey(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "192.168.1.10:8080")
	must(t, err)
	k, err := f.Sharing.RenameHostKey(ctx, f.ana, out.ID, "  Home server ")
	must(t, err)
	if k.ID != out.ID || k.Label != "Home server" {
		t.Fatalf("renamed %+v", k)
	}
	if _, err := f.Sharing.AuthenticateHostKey(ctx, out.Key); err != nil {
		t.Fatalf("the key after a rename: %v", err)
	}
	k, err = f.Sharing.RenameHostKey(ctx, f.ana, out.ID, "")
	must(t, err)
	if k.Label != "Another server" {
		t.Fatalf("an empty name: %+v", k)
	}
	_, err = f.Sharing.RenameHostKey(ctx, f.ana, out.ID, strings.Repeat("x", 81))
	wantKind(t, err, kernel.KindInvalid, "a name that is too long")
	_, err = f.Sharing.RenameHostKey(ctx, f.bao, out.ID, "Mine")
	wantKind(t, err, kernel.KindNotFound, "another account's key")
	_, err = f.Sharing.RenameHostKey(ctx, f.ana, "hk_missing", "x")
	wantKind(t, err, kernel.KindNotFound, "a missing key")
	list, err := f.Sharing.HostKeys(ctx, f.ana)
	must(t, err)
	if len(list.Keys) != 1 || list.Keys[0].Label != "Another server" {
		t.Fatalf("keys %+v", list)
	}
}

// wantFix checks that err names the page it says to open as the apps do.
func wantFix(t *testing.T, err error, page, gone string) {
	t.Helper()
	if said := err.Error(); !strings.Contains(said, page) || !strings.Contains(said, "by code") || strings.Contains(said, gone) {
		t.Errorf("%s; want it to name %s and connecting by code, not %q", said, page, gone)
	}
}

// People connect servers by code; no page makes a host key any more.
func TestAnUnknownHostKeySaysToConnectByCode(t *testing.T) {
	_, err := setup(t).Sharing.AuthenticateHostKey(ctx, sharingdomain.PrefixHostKey+"gone")
	wantKind(t, err, kernel.KindUnauthorized, "an unknown host key")
	wantFix(t, err, "Settings → Sharing", "make a new host key")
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
		Content:   sharing.CopyContent{Title: "Plan", Kind: "post", Version: 1, Post: library.PostView{Attachments: []library.AttachmentView{}}},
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

// Another server's name is counted in characters, as the refusal says, and a
// name longer than a key's label still connects: only the label is cut.
func TestAnotherServersNameIsCountedInCharacters(t *testing.T) {
	f := setup(t)
	for _, n := range []int{80, 81, 120} {
		name := strings.Repeat("ế", n)
		req, err := f.Sharing.RequestConnection(ctx, name, "192.0.2.1", false)
		must(t, err)
		waiting, err := f.Sharing.PendingConnectionByCode(ctx, req.Code)
		must(t, err)
		approved, err := f.Sharing.ApproveConnection(ctx, f.ana, "ana@acme.dev", req.Code)
		if err != nil || waiting.Name != name || approved != name {
			t.Fatalf("a name of %d characters: asked as %q, approved as %q: %v", n, waiting.Name, approved, err)
		}
		poll, err := f.Sharing.PollConnection(ctx, req.ID, req.Secret)
		must(t, err)
		k, err := f.Sharing.AuthenticateHostKey(ctx, poll.Token)
		if err != nil || poll.Status != sharing.ConnConnected || k.Label != strings.Repeat("ế", 80) {
			t.Fatalf("a name of %d characters: %s, key %+v: %v", n, poll.Status, k, err)
		}
	}
	_, err := f.Sharing.RequestConnection(ctx, strings.Repeat("ế", 121), "192.0.2.1", false)
	wantKind(t, err, kernel.KindInvalid, "a name of 121 characters")
}

// A server that asks to connect chose its own name: the person who confirms sees it on
// one line and without signs nobody sees, before and after confirming.
func TestConnectionNameIsShownAsItIsSeen(t *testing.T) {
	f := setup(t)
	for asked, want := range map[string]string{
		"Ho\u202eme\r\n\u200b": "Home",
		"Máy\u2066 của Mai":    "Máy của Mai",
		"\u200b\u2060":         "192.0.2.1",
	} {
		req, err := f.Sharing.RequestConnection(ctx, asked, "192.0.2.1", false)
		must(t, err)
		waiting, err := f.Sharing.PendingConnectionByCode(ctx, req.Code)
		must(t, err)
		approved, err := f.Sharing.ApproveConnection(ctx, f.ana, "ana@acme.dev", req.Code)
		must(t, err)
		poll, err := f.Sharing.PollConnection(ctx, req.ID, req.Secret)
		must(t, err)
		k, err := f.Sharing.AuthenticateHostKey(ctx, poll.Token)
		must(t, err)
		if waiting.Name != want || approved != want || k.Label != want {
			t.Errorf("%q: asked as %q, approved as %q, key %q", asked, waiting.Name, approved, k.Label)
		}
	}
}

// An answer that arrives before its account is deleted, and is read after,
// makes no key: it would outlive the account, whose suspension is only in
// this process's memory.
func TestADeletedAccountMakesNoHostKey(t *testing.T) {
	f := setup(t)
	must(t, f.Accounts.DeleteSelf(ctx, f.bao, mailOf(t, f, f.bao)))
	_, err := f.Sharing.AddHostKey(ctx, f.bao, "Home")
	wantKind(t, err, kernel.KindUnauthorized, "a key for an account that is gone")
	keys, err := f.Store.Sharing().ListHostKeys(ctx, f.bao)
	must(t, err)
	if len(keys) != 0 {
		t.Fatalf("keys %+v", keys)
	}
}

func mailOf(t *testing.T, f *fixture, id kernel.OwnerID) string {
	t.Helper()
	a, err := f.Accounts.Get(ctx, id)
	must(t, err)
	return a.Email
}
