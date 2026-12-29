package storetest

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const teller = kernel.OwnerID("o_teller")

// addPage makes a public copy of teller's that owner was told about at that time.
func addPage(t *testing.T, s Store, id, state string, told time.Time) *sharingdomain.Recipient {
	t.Helper()
	must(t, s.Sharing().CreateCopy(ctx, &sharing.Copy{ID: id, Owner: teller, Slug: "slug-" + id, Audience: sharingdomain.AudiencePublic,
		Content: sharing.CopyContent{Title: "Page " + id, Version: 2}, KeyID: "k_1", CreatedAt: t0, UpdatedAt: t0}))
	rc := &sharingdomain.Recipient{CopyID: id, Person: owner, State: state, CreatedAt: told, UpdatedAt: told, Page: true}
	must(t, s.Sharing().SavePageReader(ctx, teller, rc))
	must(t, s.Sharing().TellByHandle(ctx, id, owner, told))
	rc.ToldAt = told
	return rc
}

// testPageReaders: who was told about a public page has a row of its own,
// answered like a copy's, and the lists of copies never hold it.
func testPageReaders(t *testing.T, s Store) {
	st := s.Sharing()
	addPage(t, s, "c_page", sharingdomain.ShareRequest, t0)
	if _, err := st.GetPageReader(ctx, "c_page", "o_other"); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("somebody nobody told: %v", err)
	}
	if rows, err := st.ListShared(ctx, owner, "", nil, 10); err != nil || len(rows) != 0 {
		t.Errorf("among the copies: %+v %v", rows, err)
	}
	rows, err := st.ListSharedPages(ctx, owner, teller, nil, 10)
	if err != nil || len(rows) != 1 || !rows[0].IsPage || rows[0].Slug != "slug-c_page" || rows[0].Version != 2 ||
		rows[0].State != sharingdomain.ShareRequest || !rows[0].ReceivedAt.Equal(t0) {
		t.Fatalf("the page: %+v %v", rows, err)
	}
	if other, err := st.ListSharedPages(ctx, owner, "o_other", nil, 10); err != nil || len(other) != 0 {
		t.Errorf("from somebody else: %+v %v", other, err)
	}
}

// testPageReaderSuspended: somebody whose account is suspended reads neither
// the list of pages nor their row of one.
func testPageReaderSuspended(t *testing.T, s Store) {
	st := s.Sharing()
	addPage(t, s, "c_page", sharingdomain.ShareAccepted, t0)
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: owner, Role: account.RoleMember, CreatedAt: t0}))
	if _, err := st.GetOpenPageReader(ctx, "c_page", owner); err != nil {
		t.Errorf("before: %v", err)
	}
	_, err := s.Account().SetSuspended(ctx, owner, &t0)
	must(t, err)
	if rows, err := st.ListSharedPages(ctx, owner, "", nil, 10); err != nil || len(rows) != 0 {
		t.Errorf("listed: %+v %v", rows, err)
	}
	if _, err := st.GetOpenPageReader(ctx, "c_page", owner); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the page: %v", err)
	}
}

// testPageReadersSeeItsSwitch: the list has a page's end and its switch.
func testPageReadersSeeItsSwitch(t *testing.T, s Store) {
	st := s.Sharing()
	addPage(t, s, "c_page", sharingdomain.ShareAccepted, t0)
	c, err := st.GetCopy(ctx, "c_page")
	must(t, err)
	c.Page = sharingdomain.Page{EndsAt: at, OffAt: t0}
	must(t, st.SetCopyPage(ctx, c))
	if rows, err := st.ListSharedPages(ctx, owner, "", nil, 10); err != nil || len(rows) != 1 || rows[0].Page != c.Page {
		t.Errorf("listed: %+v %v", rows, err)
	}
}

// testPageReaderAnswers: an answer is kept, and a declined page is in no
// list but in what a block hides.
func testPageReaderAnswers(t *testing.T, s Store) {
	st := s.Sharing()
	rc := addPage(t, s, "c_page", sharingdomain.ShareRequest, t0)
	rc.State, rc.Prev, rc.UpdatedAt = sharingdomain.ShareDeclined, sharingdomain.ShareRequest, at
	must(t, st.UpdateRecipient(ctx, rc))
	got, err := st.GetPageReader(ctx, "c_page", owner)
	if err != nil || *got != *rc {
		t.Fatalf("answered: %+v %v, want %+v", got, err, rc)
	}
	if rows, err := st.ListSharedPages(ctx, owner, "", nil, 10); err != nil || len(rows) != 0 {
		t.Errorf("declined: %+v %v", rows, err)
	}
	if copies, err := st.ReceivedCopies(ctx, owner, teller); err != nil || len(copies) != 0 {
		t.Errorf("a public page among copies: %+v %v", copies, err)
	}
	received, err := st.ListReceived(ctx, owner, teller)
	if err != nil || len(received) != 1 || !received[0].Recipient.Page || received[0].Recipient.State != sharingdomain.ShareDeclined {
		t.Errorf("what a block hides: %+v %v", received, err)
	}
}

// testPageReaderToldAgain: somebody told again has one row still, with the
// new answer and the time of the first, until the page is unpublished.
func testPageReaderToldAgain(t *testing.T, s Store) {
	st := s.Sharing()
	addPage(t, s, "c_page", sharingdomain.ShareDeclined, t0)
	again := &sharingdomain.Recipient{CopyID: "c_page", Person: owner, State: sharingdomain.ShareAccepted, CreatedAt: at, UpdatedAt: at, Page: true}
	must(t, st.SavePageReader(ctx, teller, again))
	must(t, st.TellByHandle(ctx, "c_page", owner, at))
	readers, err := st.ListRecipients(ctx, "c_page")
	again.CreatedAt, again.ToldAt = t0, t0
	if err != nil || len(readers) != 1 || readers[0] != *again {
		t.Errorf("the page's readers: %+v %v", readers, err)
	}
	for since, want := range map[time.Time]int{t0: 1, at: 0} {
		if n, err := st.CountSendsSince(ctx, teller, since); err != nil || n.Told != want {
			t.Errorf("told since %v: %d %v, want %d", since, n.Told, err, want)
		}
	}
	reached, err := st.ListReached(ctx, teller)
	if err != nil || len(reached) != 1 || reached[0].Person != owner {
		t.Errorf("reached: %+v %v", reached, err)
	}
	must(t, st.RemoveCopy(ctx, "c_page", at))
	if rows, err := st.ListSharedPages(ctx, owner, "", nil, 10); err != nil || len(rows) != 0 {
		t.Errorf("after Unpublish: %+v %v", rows, err)
	}
	if reached, err = st.ListReached(ctx, teller); err != nil || len(reached) != 0 {
		t.Errorf("reached by a page that is gone: %+v %v", reached, err)
	}
}

// testPageInviteCountsOnce: a page counts once for each address it was given
// to, whether or not that has an account, and what an invite's claim brings
// doesn't count again. An address given a copy counts with the copies, not here.
func testPageInviteCountsOnce(t *testing.T, s Store) {
	st := s.Sharing()
	addPage(t, s, "c_page", sharingdomain.ShareRequest, t0)
	must(t, st.CreateCopy(ctx, &sharing.Copy{ID: "c_copy", Owner: teller, Slug: "slug-copy", Audience: sharingdomain.AudiencePerson,
		CreatedAt: t0, UpdatedAt: t0}))
	sent := t0.Add(time.Second)
	inv, _ := sharingdomain.NewInvite(teller, "new@acme.dev", "c_page", sent)
	copied, _ := sharingdomain.NewInvite(teller, "new@acme.dev", "c_copy", sent)
	stop, _ := sharingdomain.NewStopLink(teller, "mai@acme.dev", "c_page", sent)
	for _, i := range []*sharingdomain.Invite{inv, copied, stop, sharingdomain.NewAsked(teller, "bao@acme.dev", "c_page", sent)} {
		must(t, st.CreateShareInvite(ctx, i))
	}
	count := func(since time.Time, want int, when string) {
		t.Helper()
		if n, err := st.CountSendsSince(ctx, teller, since); err != nil || n.Told != want {
			t.Errorf("%s: %d %v, want %d", when, n.Told, err, want)
		}
	}
	count(t0, 3, "one handle and two emails")
	if n, err := st.CountShareInvitesSince(ctx, teller, t0); err != nil || n != 3 {
		t.Errorf("emails given something: %d %v, want 3", n, err)
	}
	inv.ClaimedAt = &at
	must(t, st.UpdateShareInvite(ctx, inv))
	must(t, st.SavePageReader(ctx, teller, &sharingdomain.Recipient{CopyID: "c_page", Person: "o_new", State: sharingdomain.ShareRequest,
		CreatedAt: at, UpdatedAt: at, Page: true}))
	count(t0, 3, "claimed")
	count(at, 0, "since the claim")
	for email, want := range map[string]bool{"new@acme.dev": true, "bao@acme.dev": true, "mai@acme.dev": false, "chi@acme.dev": false} {
		if asked, err := st.AskedCopyInvite(ctx, "c_page", email, t0); err != nil || asked != want {
			t.Errorf("given to %s: %v %v", email, asked, err)
		}
		if asked, err := st.AskedCopyInvite(ctx, "c_page", email, sent); err != nil || asked {
			t.Errorf("given to %s since: %v %v", email, asked, err)
		}
		if open, err := st.OpenCopyInviteTo(ctx, "c_page", email, sent); err != nil || open {
			t.Errorf("%s has an invite to collect: %v %v", email, open, err)
		}
	}
}

// testPagesArePaged: pages told in the same moment are neither skipped nor
// listed twice.
func testPagesArePaged(t *testing.T, s Store) {
	for _, id := range []string{"c_a", "c_B", "c_c", "c_D"} {
		addPage(t, s, id, sharingdomain.ShareAccepted, t0)
	}
	addPage(t, s, "c_new", sharingdomain.ShareAccepted, at)
	var got []string
	var after *sharing.SharedCursor
	for range 5 {
		rows, err := s.Sharing().ListSharedPages(ctx, owner, "", after, 2)
		must(t, err)
		for i := range rows {
			got = append(got, rows[i].ID)
			after = &sharing.SharedCursor{ReceivedAt: rows[i].ReceivedAt, ID: rows[i].ID}
		}
	}
	if want := []string{"c_new", "c_c", "c_a", "c_D", "c_B"}; !slices.Equal(got, want) {
		t.Errorf("paged: %v, want %v", got, want)
	}
}

// testInviteForOneAddress: an invite keeps who may claim it, and an open one
// is found by its address.
func testInviteForOneAddress(t *testing.T, s Store) {
	st := s.Sharing()
	inv, _ := sharingdomain.NewInvite(teller, "new@acme.dev", "c_page", t0)
	must(t, st.CreateShareInvite(ctx, inv))
	got, err := st.ShareInviteByHash(ctx, inv.TokenHash)
	if err != nil || !got.EmailOnly || got.For("other@acme.dev") || !got.For("new@acme.dev") {
		t.Errorf("read back: %+v %v", got, err)
	}
	open := func(copyID, email string, now time.Time, want bool) {
		t.Helper()
		if is, err := st.OpenCopyInviteTo(ctx, copyID, email, now); err != nil || is != want {
			t.Errorf("open for %s to %s at %v: %v %v", email, copyID, now, is, err)
		}
	}
	open("c_page", "new@acme.dev", t0, true)
	open("c_page", "other@acme.dev", t0, false)
	open("c_other", "new@acme.dev", t0, false)
	open("c_page", "new@acme.dev", inv.ExpiresAt, false)
	must(t, s.Account().CancelShareInvites(ctx, "new@acme.dev", t0))
	open("c_page", "new@acme.dev", t0, false)
}
