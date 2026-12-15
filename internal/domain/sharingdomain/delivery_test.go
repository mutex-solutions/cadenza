package sharingdomain

import (
	"testing"
)

func TestDeliverFollowsConsent(t *testing.T) {
	who := func(w string) Profile { return Profile{WhoCanSend: w} }
	cases := []struct {
		to               Profile
		contact, blocked bool
		want             Delivery
	}{
		{who(SendersApprove), false, false, AsRequest},
		{who(SendersApprove), true, false, Accept},
		{who(SendersApprove), true, true, Drop},
		{who(SendersContacts), false, false, Drop},
		{who(SendersContacts), true, false, Accept},
		{who(SendersNobody), true, false, Drop},
	}
	for _, c := range cases {
		if got := Deliver(c.to, c.contact, c.blocked); got != c.want {
			t.Errorf("%+v: %v, want %v", c, got, c.want)
		}
	}
}
