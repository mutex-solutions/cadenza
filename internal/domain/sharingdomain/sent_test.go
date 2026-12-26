package sharingdomain

import (
	"testing"
)

func TestSenderSeesSentWaitingOrOpenedByContacts(t *testing.T) {
	s := NewSent(Original{Owner: "mai", ArtifactID: "t", Title: "Title", Version: 1}, AudiencePerson, false, now)
	for _, c := range []struct {
		seen Seen
		want string
	}{
		{Seen{}, CopySent},
		{Seen{Opened: true}, CopyOpened},
		{Seen{Pending: true}, CopyPending},
		{Seen{Opened: true, Pending: true}, CopyPending},
	} {
		if got := s.State(c.seen); got != c.want {
			t.Errorf("%+v: %q, want %q", c.seen, got, c.want)
		}
	}
	s.Remove(now)
	if s.State(Seen{Opened: true}) != CopyRemoved {
		t.Error("removed")
	}
}

// A copy to an email reads "Invited", also when whoever has it was sent it at
// once, until somebody who always accepts from the sender opens it.
func TestACopyToAnEmailReadsInvitedUntilItIsOpened(t *testing.T) {
	s := &Sent{Audience: AudiencePerson, To: "mai@acme.dev"}
	for seen, want := range map[Seen]string{{}: CopyInvited, {Pending: true}: CopyInvited, {Opened: true, Pending: true}: CopyInvited, {Opened: true}: CopyOpened} {
		if got := s.State(seen); got != want {
			t.Errorf("%+v: %q, want %q", seen, got, want)
		}
	}
}

func TestSentBehindAndDue(t *testing.T) {
	s := NewSent(Original{Owner: "mai", ArtifactID: "t", Title: "Title", Version: 2}, AudiencePublic, false, now)
	if s.Behind(4) != 2 || s.State(Seen{}) != CopyPublic || s.Sync != SyncManual {
		t.Fatalf("sent: %+v", s)
	}
	if s.Due(4) {
		t.Fatal("manual copies never sync on their own")
	}
	s.SetSync(true)
	if !s.Due(4) || s.Due(2) {
		t.Fatal("kept in sync: due only when behind")
	}
}
