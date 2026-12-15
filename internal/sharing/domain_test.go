package sharing

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

var now = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func TestHandleRules(t *testing.T) {
	for h, ok := range map[string]bool{"mai": true, "mai.tran": true, "m4i_t-n": true, "m": false, "Mai": false, ".mai": false,
		"mai tran": false, "mai@x": false, "maï": false, "abcdefghijklmnopqrstuvwxyz0123456": false} {
		if err := CheckHandle(h); (err == nil) != ok {
			t.Errorf("%q: %v, want ok=%v", h, err, ok)
		}
	}
}

func TestLooksLikeFlagsConfusableNames(t *testing.T) {
	contacts := []Profile{{Owner: "mai", Handle: "mai.tran", Name: "Mai Tran"}}
	for _, p := range []Profile{{Owner: "eve", Handle: "mai-tran"}, {Owner: "eve", Handle: "rnai.tran"}, {Owner: "eve", Handle: "x", Name: "Mai  Tran"},
		{Owner: "eve", Handle: "mal.tran"}} {
		if LooksLike(p, contacts) != "mai.tran" {
			t.Errorf("%+v should look like mai.tran", p)
		}
	}
	if got := LooksLike(Profile{Owner: "mai", Handle: "mai.tran"}, contacts); got != "" {
		t.Errorf("the contact itself is flagged: %q", got)
	}
	if got := LooksLike(Profile{Owner: "bao", Handle: "bao"}, contacts); got != "" {
		t.Errorf("an unlike name is flagged: %q", got)
	}
}

func TestDeliverFollowsConsent(t *testing.T) {
	who := func(w string) Profile { return Profile{WhoCanSend: w} }
	cases := []struct {
		to               Profile
		contact, blocked bool
		want             Delivery
	}{
		{who(spec.SendersApprove), false, false, AsRequest},
		{who(spec.SendersApprove), true, false, Accept},
		{who(spec.SendersApprove), true, true, Drop},
		{who(spec.SendersContacts), false, false, Drop},
		{who(spec.SendersContacts), true, false, Accept},
		{who(spec.SendersNobody), true, false, Drop},
	}
	for _, c := range cases {
		if got := Deliver(c.to, c.contact, c.blocked); got != c.want {
			t.Errorf("%+v: %v, want %v", c, got, c.want)
		}
	}
}

func TestRecipientAnswersAndUndo(t *testing.T) {
	r := NewRecipient("c", "bao", AsRequest, false, now)
	if !r.Visible() || r.State != spec.ShareRequest {
		t.Fatalf("new request: %+v", r)
	}
	if err := r.Decide("maybe", now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown answer: %v", err)
	}
	if err := r.Decide(spec.ShareDecline, now); err != nil || r.Visible() {
		t.Fatalf("declined: %+v %v", r, err)
	}
	if err := r.Decide(spec.ShareAcceptOnce, now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answered twice: %v", err)
	}
	if err := r.Undo(now); err != nil || r.State != spec.ShareRequest {
		t.Fatalf("undo: %+v %v", r, err)
	}
	if err := r.Undo(now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("nothing to undo: %v", err)
	}
	blocked := NewRecipient("c", "bao", Drop, true, now)
	dropped := NewRecipient("c", "bao", Drop, false, now)
	if blocked.Visible() || dropped.Visible() || blocked.State != spec.ShareBlocked {
		t.Fatalf("dropped copies are never shown: %+v %+v", blocked, dropped)
	}
	accepted := NewRecipient("c", "bao", Accept, false, now)
	accepted.Hide(now)
	if accepted.Visible() || accepted.Undo(now) != nil || accepted.State != spec.ShareAccepted {
		t.Fatalf("a hidden copy comes back on undo: %+v", accepted)
	}
}

func TestSenderSeesOnlySentOrOpenedByContacts(t *testing.T) {
	s := NewSent("mai", "t", "Title", spec.AudiencePerson, 1, false, now)
	for _, c := range []struct {
		seen Seen
		want string
	}{
		{Seen{}, spec.CopySent},
		{Seen{Opened: true}, spec.CopySent},
		{Seen{Opened: true, Contact: true}, spec.CopyOpened},
		{Seen{Invited: true}, spec.CopyInvited},
	} {
		if got := s.State(c.seen); got != c.want {
			t.Errorf("%+v: %q, want %q", c.seen, got, c.want)
		}
	}
	s.Remove(now)
	if s.State(Seen{Opened: true, Contact: true}) != spec.CopyRemoved {
		t.Error("removed")
	}
}

func TestSentBehindAndDue(t *testing.T) {
	s := NewSent("mai", "t", "Title", spec.AudiencePublic, 2, false, now)
	if w := s.Wire("Mutex", 4, Seen{}); w.Behind != 2 || w.State != spec.CopyPublic || w.Sync != spec.SyncManual {
		t.Fatalf("wire: %+v", w)
	}
	if s.Due(4) {
		t.Fatal("manual copies never sync on their own")
	}
	s.SetSync(true)
	if !s.Due(4) || s.Due(2) {
		t.Fatal("kept in sync: due only when behind")
	}
}

func TestHostChecksItsAddressAndKey(t *testing.T) {
	h, err := NewHost("o", spec.ShareHostInput{URL: "https://cadenza.mutex.solutions/", Key: PrefixHostKey + "x"}, now)
	if err != nil || h.Name != "Mutex" || h.URL != "https://cadenza.mutex.solutions" || !h.AgentsMayPublish || !h.Publishes {
		t.Fatalf("host: %+v %v", h, err)
	}
	for _, u := range []string{"ftp://x.y", "https://u:p@x.y", "https://x.y/path", "x.y", "https://x.y/?q=1"} {
		if _, err := HostURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	if _, err := NewHost("o", spec.ShareHostInput{URL: "https://x.y", Key: "cz_mk_machine"}, now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a machine key as host key: %v", err)
	}
	off := false
	if err := h.Apply(spec.ShareHostSettings{AgentsMayPublish: &off}); err != nil || h.AgentsMayPublish {
		t.Fatalf("switch: %+v %v", h, err)
	}
}

func TestInviteRules(t *testing.T) {
	if err := (InviteRules{}).Check("a@b.co", spec.InvitesPerDay); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("daily limit: %v", err)
	}
	r := InviteRules{Domains: []string{"acme.com"}}
	if err := r.Check("a@acme.com", 0); err != nil {
		t.Fatal(err)
	}
	if err := r.Check("a@evil.com", 0); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("other domain: %v", err)
	}
	inv, token := NewInvite("mai", "a@acme.com", "c", now)
	if inv.TokenHash != kernel.HashSecret(token) || !inv.Open(now) || inv.Open(now.Add(InviteTTL)) {
		t.Fatalf("invite: %+v", inv)
	}
}

func TestCopyIsFrozenContent(t *testing.T) {
	if _, err := NewCopy("o", "friends", spec.CopyContent{Title: "x", Version: 1}, spec.CopyOrigin{}, now); err == nil {
		t.Fatal("unknown audience")
	}
	if _, err := NewCopy("o", spec.AudiencePublic, spec.CopyContent{Title: "x"}, spec.CopyOrigin{}, now); err == nil {
		t.Fatal("no version")
	}
	c, err := NewCopy("o", spec.AudiencePublic, spec.CopyContent{Title: "x", Version: 1}, spec.CopyOrigin{}, now)
	if err != nil || len(c.Slug) != 26 {
		t.Fatalf("copy: %+v %v", c, err)
	}
	c.Remove(now)
	if err := c.Replace(spec.CopyContent{Title: "x", Version: 2}, spec.CopyOrigin{}, now); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a removed copy is not updated: %v", err)
	}
}

func TestProfileApply(t *testing.T) {
	p := DefaultProfile("o")
	h, e, bad := "@Mai", "Mai@Example.com", "everyone"
	if err := p.Apply(spec.PeopleInput{Handle: &h}); err == nil {
		t.Fatal("uppercase handle")
	}
	h = "@mai"
	if err := p.Apply(spec.PeopleInput{Handle: &h, Email: &e}); err != nil || p.Handle != "mai" || p.Email != "mai@example.com" {
		t.Fatalf("apply: %+v %v", p, err)
	}
	if err := p.Apply(spec.PeopleInput{WhoCanSend: &bad}); err == nil {
		t.Fatal("unknown who can send")
	}
}
