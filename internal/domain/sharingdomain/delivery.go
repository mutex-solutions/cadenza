package sharingdomain

// Delivery is what happens to a copy sent to someone (R60–R64).
type Delivery int

// Deliveries.
const (
	// Drop: the recipient blocked the sender or takes nothing from them. The
	// sender sees "Sent" all the same, so a block fails quietly.
	Drop Delivery = iota
	// AsRequest: a share request with no content, which never pushes.
	AsRequest
	// Accept: straight into Shared with you, with a notification.
	Accept
)

// Deliver decides how a copy from a sender reaches a recipient.
func Deliver(to Profile, contact, blocked bool) Delivery {
	switch {
	case blocked || to.WhoCanSend == SendersNobody:
		return Drop
	case contact:
		return Accept
	case to.WhoCanSend == SendersContacts:
		return Drop
	}
	return AsRequest
}
