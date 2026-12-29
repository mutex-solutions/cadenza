package sharingdomain

import (
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Profile is how one account appears to people on this server: its handle,
// name and email, and who may send to it.
type Profile struct {
	Owner      kernel.OwnerID
	Handle     string
	Name       string
	Email      string
	WhoCanSend string
	// Kept is the handle held for the owner while Handle is empty; nobody else
	// sees it. KeptFrom is where it came from.
	Kept     string
	KeptFrom string
	// Asked says the screen that asks a new account for its handle was shown.
	Asked bool
	// ChangedAt is when a live handle was last changed for another.
	ChangedAt time.Time
	// Taken is the handle an admin took away, until the owner has another.
	Taken string
}

// ProfileChange is a change to a profile; nil fields stay as they are. The
// handle is not one of them: whether it is free is the use case's to say.
type ProfileChange struct {
	Name       *string
	Email      *string
	WhoCanSend *string
	// Seen says the screen that asks for a handle was shown.
	Seen *bool
}

// DefaultProfile is an account that never set anything: it asks first.
func DefaultProfile(owner kernel.OwnerID) Profile {
	return Profile{Owner: owner, WhoCanSend: SendersApprove}
}

// Apply changes the fields that are set, checking each.
func (p *Profile) Apply(c ProfileChange) error {
	if c.Seen != nil && *c.Seen {
		p.Asked = true
	}
	if c.Name != nil {
		name := strings.TrimSpace(*c.Name)
		if err := kernel.CheckChars("name", name, 80); err != nil {
			return err
		}
		if err := kernel.CheckName("name", name); err != nil {
			return err
		}
		p.Name = name
	}
	if c.Email != nil {
		if err := p.setEmail(*c.Email); err != nil {
			return err
		}
	}
	if c.WhoCanSend != nil {
		return p.setSenders(*c.WhoCanSend)
	}
	return nil
}

func (p *Profile) setSenders(who string) error {
	switch who {
	case SendersApprove, SendersContacts, SendersNobody:
		p.WhoCanSend = who
		return nil
	}
	return kernel.Invalid("who can send is %q", who).WithFix("use %q, %q or %q", SendersApprove, SendersContacts, SendersNobody)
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
	if name := kernel.CleanName(p.Name); name != "" {
		return name
	}
	return "@" + p.Handle
}

// maxEmail is the longest address mail can be sent to.
const maxEmail = 254

// NormalEmail checks an address and lowercases it.
func NormalEmail(s string) (string, error) {
	if err := kernel.CheckMailAddress(s); err != nil {
		return "", err
	}
	a, err := mail.ParseAddress(strings.TrimSpace(s))
	if err != nil || a.Name != "" || !strings.Contains(a.Address, ".") {
		return "", kernel.Invalid("%q is not an email address", s).WithFix("send to an email like mai@example.com, or a @handle")
	}
	if len(a.Address) > maxEmail {
		return "", kernel.Invalid("an email address has at most %d characters", maxEmail).WithFix("check the address")
	}
	return strings.ToLower(a.Address), nil
}

// ByEmail says whether to is an email address, not a @handle.
func ByEmail(to string) bool {
	to = strings.TrimSpace(to)
	return strings.Contains(to, "@") && !strings.HasPrefix(to, "@")
}

// Address is to in one spelling, to compare: a handle in lower case without
// its @, or an email.
func Address(to string) string {
	to = strings.ToLower(strings.TrimSpace(to))
	if !ByEmail(to) {
		return strings.TrimPrefix(to, "@")
	}
	if e, err := NormalEmail(to); err == nil {
		return e
	}
	return to
}

// linkLike is text a mail program may turn into a link: an address with a
// scheme or "www.", a domain, or an email address. A domain can have accents
// or unseen characters around its dot, and the full stops of Chinese and
// Japanese count as one.
var linkLike = regexp.MustCompile(`(?i)://|www\.|@|[\pL\pN][\pM\p{Cf}]*[.\x{3002}\x{FF0E}\x{FF61}]\p{Cf}*[\pL\pN]`)

// MailName is the sender's name as an email to a stranger may show it: none
// when it could become a link there.
func (p Profile) MailName() string { return MailName(p.Name) }

// MailName is a person's name as an email to a stranger may show it: none
// when it could become a link there.
func MailName(name string) string {
	name = kernel.CleanName(name)
	if linkLike.MatchString(name) {
		return ""
	}
	return name
}
