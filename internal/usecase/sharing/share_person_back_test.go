package sharing_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The role the owner chose for somebody holds whatever link they open later:
// leaving and coming back by a link that lets people edit gives no more.
func TestARoleTheOwnerChoseHoldsAfterLeaving(t *testing.T) {
	comes := map[string]func(*testing.T, *fixture) string{
		"a link for one person": func(t *testing.T, f *fixture) string {
			return f.opening(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit, OnePerson: true}).Address
		},
		"a link for several": func(t *testing.T, f *fixture) string {
			return f.opening(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit}).Address
		},
		"an emailed invitation": func(t *testing.T, f *fixture) string {
			f.gives(t, "bao@example.com", librarydomain.RoleEdit)
			token := tokenIn(t, f.lastMail(t))
			f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
			return token
		},
	}
	for name, come := range comes {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			address := come(t, f)
			f.accept(t, f.bao, address)
			f.sets(t, string(f.bao), sharing.PersonSet{Role: librarydomain.RoleView})
			x, err := f.Library.Resolve(ctx, library.Caller{Account: f.bao}, f.artifact, librarydomain.RoleView)
			must(t, err)
			must(t, f.Sharing.Leave(ctx, x))
			// Refused or let in to view: both are right.
			_, _ = f.Sharing.AcceptShareLink(ctx, f.bao, address, "")
			if f.reads(t, f.bao) == librarydomain.RoleEdit {
				t.Error("Bao may edit again; the owner had changed that to Can view")
			}
		})
	}
}

// A link that was mailed before the owner chose the role gives no more than
// that role when it is opened later, whether the person is in or only invited.
// Giving it by name again is a new choice.
func TestARoleTheOwnerChoseHoldsForAnEarlierEmail(t *testing.T) {
	for _, in := range []bool{true, false} {
		f := setupOn(t, testkit.New(t))
		if in {
			f.come(t, f.bao, "@bao", librarydomain.RoleEdit)
			f.Sharing.FinishMail()
		}
		f.gives(t, "bao@example.com", librarydomain.RoleEdit)
		token := tokenIn(t, f.lastMail(t))
		if !in {
			// Ask by email first: the same pending role sends only one email.
			f.gives(t, "@bao", librarydomain.RoleEdit)
		}
		f.sets(t, string(f.bao), sharing.PersonSet{Role: librarydomain.RoleView})
		if !in {
			wants(t, "Bao is asked", f.originals(t, f.bao), []string{"request view"})
		}
		_, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
		must(t, err)
		if !in {
			f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
		}
		wants(t, "Bao", f.reads(t, f.bao), librarydomain.RoleView)

		f.removes(t, string(f.bao))
		f.gives(t, "@bao", librarydomain.RoleView)
		f.gives(t, "bao@example.com", librarydomain.RoleEdit)
		wants(t, "given anew", f.originals(t, f.bao), []string{"request edit"})
	}
}

// Somebody invited by handle and by email has two invitations, each with its
// own role and its own end. What ended, or was taken back, gives nothing more;
// what still waits is offered and can be accepted.
func TestTwoInvitationsOfOnePersonEndByThemselves(t *testing.T) {
	const short, long = time.Hour, 48 * time.Hour
	type one struct {
		role string
		ends time.Duration
	}
	for name, c := range map[string]struct {
		handle, mail one
		takeBack     bool
		listed       []string
		asked        string
	}{
		"the email is taken back":  {one{"edit", short}, one{"view", long}, true, []string{}, ""},
		"the handle ends":          {one{"edit", short}, one{"view", long}, false, []string{"bao@example.com view invited"}, "view"},
		"the handle ends, to edit": {one{"view", short}, one{"edit", long}, false, []string{"bao@example.com edit invited"}, "edit"},
		"the email ends":           {one{"view", long}, one{"edit", short}, false, []string{"@bao view invited"}, "view"},
	} {
		for _, mailFirst := range []bool{false, true} {
			t.Run(fmt.Sprint(name, ", email first ", mailFirst), func(t *testing.T) {
				f := setup(t)
				give := func(to string, x one) sharing.SharedWith {
					out, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact,
						sharing.GiveInput{To: to, Role: x.role, EndsAt: f.Clock.Now().Add(x.ends).UnixMilli()})
					must(t, err)
					return out.With
				}
				var mailed sharing.SharedWith
				if mailFirst {
					mailed = give("bao@example.com", c.mail)
				}
				give("@bao", c.handle)
				if !mailFirst {
					mailed = give("bao@example.com", c.mail)
				}
				wants(t, "at first", f.originals(t, f.bao), []string{"request edit"})
				if c.takeBack {
					f.removes(t, mailed.LinkID)
				}
				f.Clock.Advance(2 * time.Hour)
				wants(t, "the owner's list", f.listed(t), c.listed)
				if c.asked == "" {
					wants(t, "Bao is asked", f.originals(t, f.bao), []string{})
					_, err := f.Sharing.Decide(ctx, f.bao, f.artifact, sharingdomain.ShareAcceptOnce)
					wantKind(t, err, kernel.KindNotFound, "accepting")
					return
				}
				wants(t, "Bao is asked", f.originals(t, f.bao), []string{"request " + c.asked})
				f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
				wants(t, "Bao", f.reads(t, f.bao), c.asked)
			})
		}
	}
}

// An address that becomes a person's later leaves the line of their handle as
// it is, too, and gives them both.
func TestAnAddressConfirmedLaterLeavesTheLineOfTheHandle(t *testing.T) {
	f := setup(t)
	f.gives(t, "new@acme.dev", librarydomain.RoleEdit)
	token := tokenIn(t, f.lastMail(t))
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	f.Handle(t, dan, "dan")
	f.gives(t, "@dan", librarydomain.RoleView)
	_, err := f.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	wants(t, "the two lines", f.listed(t), []string{"@dan view invited", "new@acme.dev edit invited"})
	wants(t, "Dan is asked", f.originals(t, dan), []string{"request edit"})
}

// The apps of somebody invited by handle and by email hear when what they are
// offered changes, and nothing when it doesn't or when they said no.
func TestAChangedOfferIsToldToThePerson(t *testing.T) {
	for name, c := range map[string]struct {
		handle  string
		decline bool
		want    [2]int // after another role, and after taking the email back
	}{
		"it gives more":        {librarydomain.RoleView, false, [2]int{1, 1}},
		"they have more":       {librarydomain.RoleEdit, false, [2]int{0, 0}},
		"they said no to both": {librarydomain.RoleView, true, [2]int{0, 0}},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.gives(t, "@bao", c.handle)
			mailed := f.gives(t, "bao@example.com", librarydomain.RoleView)
			if c.decline {
				f.decides(t, f.bao, sharingdomain.ShareDecline)
			}
			for i, do := range []func(){
				func() { f.sets(t, mailed.LinkID, sharing.PersonSet{Role: librarydomain.RoleEdit}) },
				func() { f.removes(t, mailed.LinkID) },
			} {
				before := f.told(t, f.bao, eventlogdomain.EventSharedChanged)
				do()
				if n := f.told(t, f.bao, eventlogdomain.EventSharedChanged) - before; n != c.want[i] {
					t.Errorf("change %d: told %d times, want %d", i+1, n, c.want[i])
				}
			}
		})
	}
}

func TestUsedLinkKeepsTheNewInvitationRole(t *testing.T) {
	f := setup(t)
	link := f.opening(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit, OnePerson: true})
	f.accept(t, f.bao, link.Address)
	f.removes(t, string(f.bao))
	f.gives(t, "@bao", librarydomain.RoleView)
	f.accept(t, f.bao, link.Address)
	f.wantRole(t, "new invitation", f.bao, librarydomain.RoleView)
}

func TestUsedEmailKeepsTheNewInvitationRole(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	token := tokenIn(t, f.lastMail(t))
	f.accept(t, f.bao, token)
	f.removes(t, string(f.bao))
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	f.accept(t, f.bao, token)
	f.wantRole(t, "new invitation", f.bao, librarydomain.RoleView)
}
