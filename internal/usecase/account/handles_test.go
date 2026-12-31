package account_test

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestAnInvitedMemberHasAHandleKept(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	out, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai.tran@acme.dev"})
	must(t, err)
	a, err := e.Accounts.AcceptInvite(ctx, tokenOf(t, out.Link), "mai.tran@acme.dev", "Mai Tran")
	must(t, err)
	p, err := e.Sharing.People(ctx, a.ID)
	must(t, err)
	if p.Handle != "" || p.Suggested != "mai.tran" || !p.AskHandle {
		t.Fatalf("%+v", p.Names)
	}
}

// An admin takes a handle away: nobody gets it again, the person reads why
// in their security log and an email and has another one kept; what they
// sent stays, under the new one once it is live.
func TestAnAdminTakesAHandleAway(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	e.Handle(t, owner, "ana")
	bao, _ := e.Person(t, "mai.boss")
	d, err := e.Library.SaveDraft(ctx, bao, library.DraftInput{Title: "Plan", Body: "text"})
	must(t, err)
	art, err := e.Library.PublishDraft(ctx, bao, library.PublishDraftInput{ID: d.ID})
	must(t, err)

	wantKind(t, e.Accounts.RemoveHandle(ctx, bao, owner, "ana"), kernel.KindForbidden, "a member")
	wantKind(t, e.Accounts.RemoveHandle(ctx, owner, bao, "bao.other"), kernel.KindConflict, "a handle they no longer have")
	must(t, e.Accounts.RemoveHandle(ctx, owner, bao, "@mai.boss"))
	wantKind(t, e.Accounts.RemoveHandle(ctx, owner, bao, "mai.boss"), kernel.KindConflict, "taking it twice")

	handleRemovalIsTold(t, e, bao)
	p, err := e.Sharing.People(ctx, bao)
	must(t, err)
	if p.Handle != "" || p.HandleTaken != "mai.boss" || p.Suggested == "" || p.Suggested == "mai.boss" {
		t.Fatalf("%+v", p.Names)
	}
	// A send whose line still showed the old one: nothing goes out.
	_, err = e.Sharing.Send(ctx, bao, art.ArtifactID, sharing.SendInput{To: "@ana", As: "mai.boss"})
	if e, _ := errors.AsType[*kernel.Error](err); e == nil || e.Reason != kernel.ReasonHandleChanged || !slices.Equal(e.Free, []string{p.Suggested}) {
		t.Fatalf("sent under the handle taken away: %+v", err)
	}
	// The next one goes out under the new one.
	_, err = e.Sharing.Send(ctx, bao, art.ArtifactID, sharing.SendInput{To: "@ana"})
	must(t, err)
	got, err := e.Sharing.Shared(ctx, owner, "")
	must(t, err)
	if len(got.Items) != 1 {
		t.Fatalf("the owner got %+v", got.Items)
	}
	if from := got.Items[0].From; from.Handle != p.Suggested || from.Was != "" || from.UsedBefore != "" {
		t.Fatalf("the owner sees %+v", from)
	}
	for _, who := range []kernel.OwnerID{bao, owner} {
		handle := "mai-b0ss"
		e.Clock.Advance(1000 * sharingdomain.HandleHeldFor)
		if _, err := e.Sharing.SetPeople(ctx, who, sharing.PeopleInput{Handle: &handle}); !kernel.HasReason(err, kernel.ReasonHandleNotFree) {
			t.Errorf("%s can have it again: %v", who, err)
		}
	}
}

// handleRemovalIsTold checks both logs and the email after an admin took
// @mai.boss from who.
func handleRemovalIsTold(t *testing.T, e *testkit.Env, who kernel.OwnerID) {
	t.Helper()
	log, err := e.Accounts.AdminLog(ctx, account.AdminLogQuery{})
	must(t, err)
	if s := fmt.Sprintf("%+v", log.Items); strings.Count(s, "handle-remove") != 1 || !strings.Contains(s, "@mai.boss") {
		t.Errorf("admin log %s", s)
	}
	mine, err := e.Signin.SecurityLog(ctx, who)
	must(t, err)
	if s := fmt.Sprintf("%+v", mine); !strings.Contains(s, "handle_removed") || !strings.Contains(s, "@mai.boss") {
		t.Errorf("security log %s", s)
	}
	if m := e.Mail.Last(); m.To != "mai.boss@example.com" || !strings.Contains(m.Text, "@mai.boss") ||
		!strings.Contains(m.Text, "you are offered another one") || strings.Contains(m.Text, "You have another") {
		t.Errorf("mail %+v", m)
	}
}

// An account made from an export is offered the handle it had, and one like
// it when somebody has that already.
func TestAnImportOffersTheHandleFromTheExport(t *testing.T) {
	src := testkit.New(t)
	ana, _ := src.Public(t)
	src.Handle(t, ana, "ana.le")
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, ana, &buf))
	for taken, want := range map[bool]string{false: `^ana\.le$`, true: `^ana\.le\.[1-9]\d$`} {
		dst := testkit.New(t)
		dst.Public(t)
		me, _ := dst.Member(t, "someone@example.com", account.RoleMember)
		if taken {
			dst.Person(t, "ana.le")
		}
		must(t, importInto(t, dst, me, buf.Bytes()))
		p, err := dst.Sharing.People(ctx, me)
		must(t, err)
		if p.Handle != "" || !regexp.MustCompile(want).MatchString(p.Suggested) || p.SuggestedFrom != sharingdomain.KeptFromExport {
			t.Errorf("taken %v: %+v", taken, p.Names)
		}
	}
}

// Only who is an admin right now takes a handle away: the role is read again
// with the change, as it may have ended since the request came in. The same
// goes for every other change to an account.
func TestOnlyAnAdminOfNowChangesAnotherAccount(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	was, _ := e.Member(t, "was@example.com", account.RoleAdmin)
	bao, _ := e.Person(t, "bao")
	must(t, e.Accounts.SetRole(ctx, owner, was, account.RoleMember))
	wantKind(t, e.Accounts.RemoveHandle(ctx, was, bao, "bao"), kernel.KindForbidden, "a former admin takes a handle")
	wantKind(t, e.Accounts.SetRole(ctx, was, bao, account.RoleAdmin), kernel.KindForbidden, "a former admin makes an admin")
	must(t, e.Accounts.SetRole(ctx, owner, was, account.RoleAdmin))
	must(t, e.Accounts.Suspend(ctx, owner, was, account.SuspendInput{Suspended: true}))
	wantKind(t, e.Accounts.RemoveHandle(ctx, was, bao, "bao"), kernel.KindForbidden, "a suspended admin takes a handle")
	if p, err := e.Sharing.People(ctx, bao); err != nil || p.Handle != "bao" {
		t.Fatalf("bao is @%s, %v", p.Handle, err)
	}
}

// The admin log keeps that a handle was taken away, but not which once the
// account is gone.
func TestADeletedAccountsTakenHandleLeavesTheAdminLog(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	bao, _ := e.Person(t, "bao")
	must(t, e.Accounts.RemoveHandle(ctx, owner, bao, "bao"))
	must(t, e.Accounts.DeleteSelf(ctx, bao, "bao@example.com"))
	log, err := e.Accounts.AdminLog(ctx, account.AdminLogQuery{})
	must(t, err)
	if s := fmt.Sprintf("%+v", log.Items); strings.Count(s, "handle-remove") != 1 || strings.Contains(s, "@bao ") || strings.Contains(s, "@bao}") {
		t.Fatalf("admin log %s", s)
	}
}

// Nobody gets a deleted account's handle for 90 days.
func TestADeletedAccountsHandleIsHeld(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	mai, _ := e.Person(t, "mai")
	must(t, setHandle(e, mai, "mai.old"))
	must(t, e.Accounts.DeleteSelf(ctx, mai, "mai@example.com"))

	bao, _ := e.Person(t, "bao")
	if err := setHandle(e, bao, "mai.old"); !kernel.HasReason(err, kernel.ReasonHandleNotFree) {
		t.Fatalf("a deleted account's handle: %v", err)
	}
	e.Clock.Advance(sharingdomain.HandleHeldFor)
	must(t, setHandle(e, bao, "mai.old"))
}

func setHandle(e *testkit.Env, who kernel.OwnerID, handle string) error {
	_, err := e.Sharing.SetPeople(ctx, who, sharing.PeopleInput{Handle: &handle})
	return err
}
