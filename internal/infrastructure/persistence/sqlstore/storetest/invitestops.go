package storetest

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// stoppedMail is the address of guest, who stops all invites to it.
const stoppedMail = "eve@example.com"

func invitesTo(t *testing.T, st sharing.Store, email string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		inv, _ := sharingdomain.NewInvite(owner, email, id, t0)
		must(t, st.CreateShareInvite(ctx, inv))
	}
}

func heldCopy(t *testing.T, st sharing.Store, id, audience string) {
	t.Helper()
	must(t, st.CreateCopy(ctx, &sharing.Copy{ID: id, Owner: owner, Slug: "slug-" + id, Audience: audience,
		Content: sharing.CopyContent{Title: id, Version: 1}, KeyID: "k_1", CreatedAt: t0, UpdatedAt: t0}))
}

// testEndMailedShares: what was given to an address stops waiting for the
// account that has it, and nothing else changes.
func testEndMailedShares(t *testing.T, s Store) {
	withAccounts(t, s)
	for name, test := range map[string]func(*testing.T, Store, func(...string)){
		"artifacts": endMailedPeople, "copies": endMailedCopies, "pages": endMailedPages,
	} {
		test(t, s, func(want ...string) {
			t.Helper()
			ended, err := s.Account().EndMailedShares(ctx, stoppedMail, t0.Add(time.Minute))
			must(t, err)
			got := make([]string, 0, len(ended))
			for _, e := range ended {
				got = append(got, string(e.Person)+" "+e.ID)
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s: ended %q, want %q", name, got, want)
			}
		})
	}
}

func endMailedPeople(t *testing.T, s Store, ends func(...string)) {
	st := s.Sharing()
	stands := func(id string) string {
		t.Helper()
		p, err := st.GetSharePerson(ctx, id, guest)
		must(t, err)
		return fmt.Sprintf("%s %q until %s", p.State, p.LinkID, p.EndsAt.Sub(t0))
	}
	ids, want := map[string]string{}, map[string]string{}
	for _, c := range []struct{ link, state, by, want string }{
		{"sl_mail", librarydomain.ShareInvited, sharing.CameByEmail, `declined "sl_mail" until 1m0s`},
		{"sl_both", librarydomain.ShareInvited, sharing.CameByHandle, `invited "" until 1h0m0s`},
		{"sl_in", librarydomain.ShareIn, sharing.CameByEmail, `in "sl_in" until 1h0m0s`},
		{"sl_else", librarydomain.ShareInvited, sharing.CameByEmail, `invited "sl_else" until 1h0m0s`},
	} {
		id := newAgentWork(t, s, c.link, false).thread
		p := opened(owner, id, guest)
		p.State, p.CameBy, p.LinkID, p.SentToSealed, p.EndsAt = c.state, c.by, c.link, "to", t0.Add(time.Hour)
		must(t, st.PutSharePerson(ctx, p))
		must(t, st.CreateMailedLink(ctx, mailed(c.link, id, librarydomain.RoleEdit)))
		ids[c.link], want[id] = id, c.want
	}
	invitesTo(t, st, stoppedMail, "sl_mail", "sl_both", "sl_in")
	invitesTo(t, st, "elsewhere@acme.dev", "sl_else")
	ends(string(guest)+" "+ids["sl_mail"], string(guest)+" "+ids["sl_both"])
	for id, want := range want {
		if got := stands(id); got != want {
			t.Errorf("%s: %s, want %s", id, got, want)
		}
	}
	ends() // a second time there is nothing to end
}

func endMailedCopies(t *testing.T, s Store, ends func(...string)) {
	st := s.Sharing()
	was := map[string]string{"c_mail": sharingdomain.ShareRequest, "c_has": sharingdomain.ShareAccepted, "c_handle": sharingdomain.ShareRequest}
	for id, state := range was {
		heldCopy(t, st, id, sharingdomain.AudiencePerson)
		must(t, st.CreateRecipient(ctx, &sharingdomain.Recipient{CopyID: id, Person: guest, State: state, CreatedAt: t0, UpdatedAt: t0}))
	}
	invitesTo(t, st, stoppedMail, "c_mail", "c_has")
	stop, _ := sharingdomain.NewStopLink(owner, stoppedMail, "c_handle", t0) // sent by handle
	must(t, st.CreateShareInvite(ctx, stop))
	ends(string(guest) + " c_mail")
	was["c_mail"] = sharingdomain.ShareDeclined
	for id, want := range was {
		if rc, err := st.GetRecipient(ctx, id, guest); err != nil || rc.State != want || rc.Prev != "" {
			t.Errorf("%s: %+v %v, want %s", id, rc, err, want)
		}
	}
}

func endMailedPages(t *testing.T, s Store, ends func(...string)) {
	st := s.Sharing()
	for _, id := range []string{"c_page", "c_pageboth"} {
		heldCopy(t, st, id, sharingdomain.AudiencePublic)
		for _, who := range []kernel.OwnerID{guest, "o_third"} {
			must(t, st.SavePageReader(ctx, owner, &sharingdomain.Recipient{CopyID: id, Person: who, State: sharingdomain.ShareRequest, CreatedAt: t0, UpdatedAt: t0, Page: true}))
		}
	}
	invitesTo(t, st, stoppedMail, "c_page", "c_pageboth")
	must(t, st.TellByHandle(ctx, "c_pageboth", guest, t0))
	ends(string(guest) + " c_page")
	for _, c := range []struct {
		id   string
		who  kernel.OwnerID
		want string
	}{{"c_page", guest, sharingdomain.ShareDeclined}, {"c_page", "o_third", sharingdomain.ShareRequest}, {"c_pageboth", guest, sharingdomain.ShareRequest}} {
		if rc, err := st.GetPageReader(ctx, c.id, c.who); err != nil || rc.State != c.want {
			t.Errorf("%s of %s: %+v %v, want %s", c.id, c.who, rc, err, c.want)
		}
	}
}

// Each address stops invites for itself, whatever its name looks like. A stop
// kept without an address stops nobody.
func testInviteStopAddresses(t *testing.T, s Store) {
	accounts := account.NewService(account.Deps{Store: s.Account(), Clock: fixedClock{}})
	stopped := func(address string, want bool) {
		t.Helper()
		if got, err := accounts.InvitesStopped(ctx, address); err != nil || got != want {
			t.Errorf("%q stopped: %v %v, want %v", address, got, err, want)
		}
	}
	must(t, s.Account().AddInviteStop(ctx, "", t0))
	stopped("mai le@x.dev", false)
	stopped("", false)
	must(t, accounts.StopInvitesTo(ctx, "Mai Le@x.dev"))
	stopped("mai le@x.dev", true)
	stopped("bo tran@x.dev", false)
	must(t, accounts.StopInvitesTo(ctx, " Chi@x.dev"))
	stopped("chi@X.dev", true)
	if err := accounts.StopInvitesTo(ctx, " "); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a stop without an address: %v", err)
	}
}
