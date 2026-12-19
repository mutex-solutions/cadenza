package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Settings → People: handle rules, who can send, always-accept and blocked
// lists, and a look-alike flag on strangers (R63, R74).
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
	f.send(t, "@chi")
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

// A stranger whose handle looks like a contact's is flagged (R74).
func TestLookAlikeIsFlagged(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.bao, string(f.chi), true))
	h := "chl"
	_, err := f.Sharing.SetPeople(ctx, f.ana, sharing.PeopleInput{Handle: &h})
	must(t, err)
	f.send(t, "@bao")
	if got := f.shared(t, f.bao); got[0].From.LooksLike != "chi" {
		t.Fatalf("look-alike %+v", got[0].From)
	}
}
