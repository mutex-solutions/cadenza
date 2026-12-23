package account_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// busyMember is a member with a machine, an agent session, an artifact with
// a file of its own and one the owner holds too, and a star.
type busyMember struct {
	id                  kernel.OwnerID
	token, mk, sk       string
	ownFile, sharedFile media.FileRef
	thread              string
}

func newBusyMember(t *testing.T, e *testkit.Env) busyMember {
	t.Helper()
	e.Public(t)
	b := busyMember{}
	b.id, b.token = e.Member(t, "mai@example.com", account.RoleMember)
	start, err := e.Access.PairStart(ctx, "mai-laptop", access.PairOrigin{Private: true, Addr: "192.168.1.30"})
	must(t, err)
	_, err = e.Access.PairApprove(ctx, b.id, start.Code, "mai-laptop")
	must(t, err)
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	must(t, err)
	b.mk = poll.MachineKey
	var actor library.Actor
	b.sk, actor = e.Session(t, b.mk, "mai-session")
	b.ownFile = e.UploadAs(t, actor, "mine.png", media.TypePNG, []byte("only mai has these bytes"))
	b.sharedFile = e.UploadAs(t, actor, "both.png", media.TypePNG, []byte("the owner has these bytes too"))
	out, err := e.Library.Show(ctx, actor, library.ShowInput{Title: "Mai's plan", Summary: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &b.ownFile}, {File: &b.sharedFile}}})
	must(t, err)
	b.thread = out.ThreadID
	// The owner posts the same bytes, so they hold them too.
	_, owner := e.Session(t, e.Machine(t, "owner-vm"), "owner-session")
	same := e.UploadAs(t, owner, "both.png", media.TypePNG, []byte("the owner has these bytes too"))
	_, err = e.Library.Show(ctx, owner, library.ShowInput{Title: "Owner's copy", Summary: "x", RetryID: "r2",
		Attachments: []library.AttachmentInput{{File: &same}}})
	must(t, err)
	return b
}

// Deleting your own account removes everything it keeps: its artifacts and
// rows, its sign-ins, machines and agent keys at once, and the bytes of
// files nobody else holds. The address can make a new account afterwards.
func TestDeleteSelfRemovesEverything(t *testing.T) {
	e := testkit.New(t)
	b := newBusyMember(t, e)
	wantKind(t, e.Accounts.DeleteSelf(ctx, b.id, "someone@else.com"), kernel.KindInvalid, "a wrong confirmation")
	must(t, e.Accounts.DeleteSelf(ctx, b.id, " MAI@example.com "))

	for _, tok := range []string{b.token, b.mk, b.sk} {
		if _, err := e.Access.Authenticate(ctx, tok); err == nil {
			t.Fatalf("a credential still works: %.8s…", tok)
		}
	}
	rows := 0
	must(t, e.Store.Archive().ExportRows(ctx, b.id, func(string, account.Row) error { rows++; return nil }))
	if rows != 0 {
		t.Fatalf("%d rows of the account are left", rows)
	}
	if _, ok := e.Blobs.Get(b.ownFile.SHA256); ok {
		t.Fatal("the bytes only the account held are still stored")
	}
	if _, ok := e.Blobs.Get(b.sharedFile.SHA256); !ok {
		t.Fatal("bytes the owner holds too were dropped")
	}
	if _, err := e.Accounts.ByEmail(ctx, "mai@example.com"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the account is still there: %v", err)
	}
	again, _ := e.Member(t, "mai@example.com", account.RoleMember)
	if again == b.id {
		t.Fatal("the address made the same account again")
	}
}

// The owner can't delete their own account: a server always has its owner.
func TestOwnerCantDeleteThemselves(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	me, err := e.Accounts.Me(ctx, owner)
	must(t, err)
	confirm := me.Email
	if confirm == "" {
		confirm = string(owner)
	}
	wantKind(t, e.Accounts.DeleteSelf(ctx, owner, confirm), kernel.KindForbidden, "the owner")
}

// Admins delete members; only the owner deletes admins; nobody deletes the
// owner or themselves this way.
func TestDeleteMemberRules(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	admin, _ := e.Member(t, "ada@example.com", account.RoleAdmin)
	other, _ := e.Member(t, "otto@example.com", account.RoleAdmin)
	member, _ := e.Member(t, "mo@example.com", account.RoleMember)
	wantKind(t, e.Accounts.DeleteMember(ctx, admin, other, "otto@example.com"), kernel.KindForbidden, "an admin deleting an admin")
	wantKind(t, e.Accounts.DeleteMember(ctx, admin, owner, string(owner)), kernel.KindForbidden, "an admin deleting the owner")
	wantKind(t, e.Accounts.DeleteMember(ctx, admin, admin, "ada@example.com"), kernel.KindForbidden, "an admin deleting themselves")
	wantKind(t, e.Accounts.DeleteMember(ctx, admin, member, "nope"), kernel.KindInvalid, "a wrong confirmation")
	must(t, e.Accounts.DeleteMember(ctx, admin, member, "mo@example.com"))
	must(t, e.Accounts.DeleteMember(ctx, owner, other, "otto@example.com"))
	list, err := e.Accounts.Accounts(ctx)
	must(t, err)
	for _, a := range list.Accounts {
		if a.ID == string(member) || a.ID == string(other) {
			t.Fatalf("a deleted account is listed: %+v", a)
		}
	}
}

// The deletion re-checks the actor inside its transaction: an admin demoted
// since can't finish it. A deletion is logged with it, and the invites the
// deleted admin sent stop working.
func TestDeletionRechecksTheActorAndClosesItsInvites(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	admin, _ := e.Member(t, "ana@example.com", account.RoleAdmin)
	m1, _ := e.Member(t, "mai@example.com", account.RoleMember)
	m2, _ := e.Member(t, "bao@example.com", account.RoleMember)
	_, err := e.Accounts.Invite(ctx, admin, account.InviteInput{Email: "new@example.com"})
	must(t, err)
	must(t, e.Accounts.DeleteMember(ctx, admin, m1, "mai@example.com"))
	must(t, e.Accounts.SetRole(ctx, owner, admin, account.RoleMember))
	wantKind(t, e.Accounts.DeleteMember(ctx, admin, m2, "bao@example.com"), kernel.KindForbidden, "a demoted admin")
	wantKind(t, e.Accounts.DeleteMember(ctx, owner, m1, "mai@example.com"), kernel.KindNotFound, "a second deletion")
	log, err := e.Accounts.AdminLog(ctx)
	must(t, err)
	deletes := 0
	for _, a := range log.Items {
		if a.Action == "delete" {
			deletes++
		}
	}
	if deletes != 1 {
		t.Fatalf("%d deletions logged, want 1: %+v", deletes, log.Items)
	}
	must(t, e.Accounts.DeleteMember(ctx, owner, admin, "ana@example.com"))
	inv, err := e.Accounts.Invites(ctx)
	must(t, err)
	if len(inv.Invites) != 0 {
		t.Fatalf("the deleted admin's invites stay: %+v", inv.Invites)
	}
}

// Storage that is down while an account is deleted: the next sweep deletes
// the bytes nobody else has.
func TestDeletedAccountsFilesGoOnceStorageIsBack(t *testing.T) {
	e := testkit.New(t)
	b := newBusyMember(t, e)
	e.Blobs.Down = true
	must(t, e.Accounts.DeleteSelf(ctx, b.id, "mai@example.com"))
	e.Blobs.Down = false
	_, err := e.Library.Sweep(ctx)
	must(t, err)
	if _, ok := e.Blobs.Get(b.ownFile.SHA256); ok {
		t.Fatal("a deleted account's file stayed after storage came back")
	}
	if _, ok := e.Blobs.Get(b.sharedFile.SHA256); !ok {
		t.Fatal("a file the owner has too was deleted")
	}
}
