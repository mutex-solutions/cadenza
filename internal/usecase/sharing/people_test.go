package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Settings → People: handle rules, who can send, always-accept and blocked
// lists, and a look-alike flag on strangers.
func TestPeopleSettings(t *testing.T) {
	f := setup(t)
	taken := "bao"
	_, err := f.Sharing.SetPeople(ctx, f.chi, sharing.PeopleInput{Handle: &taken})
	wantKind(t, err, kernel.KindConflict, "a handle someone has")
	contacts := sharingdomain.SendersContacts
	p, err := f.Sharing.SetPeople(ctx, f.chi, sharing.PeopleInput{WhoCanSend: &contacts})
	must(t, err)
	if p.WhoCanSend != contacts || p.Handle != "chi" {
		t.Fatalf("people %+v", p)
	}
	if s := f.send(t, "@chi"); s.State != sharingdomain.CopyPending || len(f.shared(t, f.chi)) != 0 {
		t.Fatal("only contacts may send")
	}
	must(t, f.Sharing.Always(ctx, f.chi, string(f.ana), true))
	f.sendOf(t, f.publish(t, ""), "@chi")
	if got := f.shared(t, f.chi); len(got) != 1 || got[0].State != sharingdomain.ShareAccepted {
		t.Fatalf("a contact's send %+v", got)
	}
	must(t, f.Sharing.Block(ctx, f.chi, string(f.ana), true))
	p, err = f.Sharing.People(ctx, f.chi)
	must(t, err)
	if len(p.Contacts) != 0 || len(p.Blocked) != 1 {
		t.Fatalf("blocking drops the contact %+v", p)
	}
	must(t, f.Sharing.Block(ctx, f.chi, string(f.ana), false))
	wantKind(t, f.Sharing.Always(ctx, f.chi, "o_nobody", true), kernel.KindNotFound, "an unknown person")
}

// New look-alikes are refused, but a server from before may hold some.
func TestLookAlikeIsFlagged(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.bao, string(f.chi), true))
	p := sharingdomain.DefaultProfile(f.ana)
	p.Handle = "chl"
	must(t, f.Store.Sharing().SaveProfile(ctx, p))
	f.send(t, "@bao")
	if got := f.shared(t, f.bao); got[0].From.LooksLike != "chi" {
		t.Fatalf("look-alike %+v", got[0].From)
	}
}

// Settings → People lists who you sent to by handle, so their page is one
// press away before they send anything back; not someone already listed,
// reached by email, or whose copy you removed.
func TestPeopleListsWhoYouSentTo(t *testing.T) {
	f := setup(t)
	p, err := f.Sharing.People(ctx, f.ana)
	must(t, err)
	if p.SentTo == nil || len(p.SentTo) != 0 {
		t.Fatalf("before any send %+v", p.SentTo)
	}
	toBao := f.send(t, "@bao")
	f.sendOf(t, f.publish(t, ""), "chi")
	p, err = f.Sharing.People(ctx, f.ana)
	must(t, err)
	got := map[string]bool{}
	for _, x := range p.SentTo {
		got[x.Handle] = true
	}
	if len(p.SentTo) != 2 || !got["bao"] || !got["chi"] {
		t.Fatalf("sent to %+v, want bao and chi", p.SentTo)
	}
	must(t, f.Sharing.Always(ctx, f.ana, string(f.chi), true))
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, toBao.ID))
	p, err = f.Sharing.People(ctx, f.ana)
	must(t, err)
	if len(p.SentTo) != 0 || len(p.Contacts) != 1 {
		t.Fatalf("a contact and a removed copy still listed: %+v", p)
	}
	f.sendOf(t, f.publish(t, ""), "bao@example.com")
	p, err = f.Sharing.People(ctx, f.ana)
	must(t, err)
	if len(p.SentTo) != 0 {
		t.Fatalf("a send by email shows the handle behind it: %+v", p.SentTo)
	}
}

func TestComposedProfileName(t *testing.T) {
	f := setup(t)
	name := strings.Repeat("e\u0302\u0301", 80)
	_, err := f.Sharing.SetPeople(ctx, f.chi, sharing.PeopleInput{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	if p := f.people(t, f.chi); p.Name != strings.Repeat("ế", 80) {
		t.Error("stored name is not composed")
	}
}
