package sharing

import (
	"net/mail"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Profile is how one account appears to people on this server: its handle,
// name and email, and who may send to it (R63, R74).
type Profile struct {
	Owner      kernel.OwnerID
	Handle     string
	Name       string
	Email      string
	WhoCanSend string
}

// DefaultProfile is an account that never set anything: it asks first.
func DefaultProfile(owner kernel.OwnerID) Profile {
	return Profile{Owner: owner, WhoCanSend: spec.SendersApprove}
}

// Apply changes the fields set in in, checking each.
func (p *Profile) Apply(in spec.PeopleInput) error {
	if in.Handle != nil {
		h := strings.TrimPrefix(strings.TrimSpace(*in.Handle), "@")
		if err := CheckHandle(h); err != nil {
			return err
		}
		p.Handle = h
	}
	if in.Name != nil {
		if err := kernel.CheckText("name", *in.Name, 80); err != nil {
			return err
		}
		p.Name = strings.TrimSpace(*in.Name)
	}
	if in.Email != nil {
		if err := p.setEmail(*in.Email); err != nil {
			return err
		}
	}
	if in.WhoCanSend != nil {
		switch *in.WhoCanSend {
		case spec.SendersApprove, spec.SendersContacts, spec.SendersNobody:
			p.WhoCanSend = *in.WhoCanSend
		default:
			return kernel.Invalid("who can send is %q", *in.WhoCanSend).
				WithFix("use %q, %q or %q", spec.SendersApprove, spec.SendersContacts, spec.SendersNobody)
		}
	}
	return nil
}

func (p *Profile) setEmail(s string) error {
	if strings.TrimSpace(s) == "" {
		p.Email = ""
		return nil
	}
	e, err := NormalEmail(s)
	if err != nil {
		return err
	}
	p.Email = e
	return nil
}

// Label is the person's name, or their handle when they have none.
func (p Profile) Label() string {
	if p.Name != "" {
		return p.Name
	}
	return "@" + p.Handle
}

// NormalEmail checks an address and lowercases it.
func NormalEmail(s string) (string, error) {
	a, err := mail.ParseAddress(strings.TrimSpace(s))
	if err != nil || a.Name != "" || !strings.Contains(a.Address, ".") {
		return "", kernel.Invalid("%q is not an email address", s).WithFix("send to an email like mai@example.com, or a @handle")
	}
	return strings.ToLower(a.Address), nil
}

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
	case blocked || to.WhoCanSend == spec.SendersNobody:
		return Drop
	case contact:
		return Accept
	case to.WhoCanSend == spec.SendersContacts:
		return Drop
	}
	return AsRequest
}
