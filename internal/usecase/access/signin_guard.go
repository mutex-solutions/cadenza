package access

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SecurityChange guards changing how the account signs in or is recovered
// (passkeys, recovery codes, the email address): it needs a sign-in from the
// last 10 minutes, made on this device or the browser that signed this app
// in. A device approved by code never counts: whoever holds it has not
// proved who they are. In Local mode a device the owner approved on their
// own server keeps the access it had.
func (s *Signin) SecurityChange(ctx context.Context, p *accessdomain.Principal) error {
	if s.localMode() && p.DeviceID == "" {
		return nil
	}
	return s.RecentSignIn(ctx, p)
}

// byCode reports whether p's device, or a sign-in it was handed from, was
// approved by code.
func (s *Signin) byCode(ctx context.Context, p *accessdomain.Principal) (bool, error) {
	id := p.DeviceID
	for hops := 0; id != "" && hops < 4; hops++ {
		if strings.HasPrefix(id, accessdomain.ParentWebSession) {
			return false, nil
		}
		d, err := s.d.Store.GetSigninDevice(ctx, id)
		if kernel.Is(err, kernel.KindNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if d.ApprovedBy != "" {
			return true, nil
		}
		id = d.Parent
	}
	return false, nil
}

// noticeWindow is how long an emailed notice may wait in the outbox.
const noticeWindow = time.Hour

// Only after a new device commits, never on renewal or a failed attempt. The
// email with the code told of a sign-in by email already, but not of an app
// that a browser handed it on to.
func (s *Signin) notifySignin(ctx context.Context, d *accessdomain.Device) {
	if d.Method == MethodEmail && d.Parent == "" {
		return
	}
	_ = s.deviceMail(ctx, CodeApproval{Account: d.Account, Device: d.Name, Where: d.Where})
}

// ApprovedByCode emails the account that a device was signed in to it by
// code: the in-app notice reaches only devices that the new one can sign
// out. Best effort: the sign-in has already happened.
func (s *Signin) ApprovedByCode(ctx context.Context, n CodeApproval) error {
	return s.deviceMail(ctx, n)
}

func (s *Signin) deviceMail(ctx context.Context, n CodeApproval) error {
	if !s.mailReady() {
		return nil
	}
	acct, err := s.account(ctx, n.Account)
	if err != nil || acct.Email == "" {
		return err
	}
	place, err := s.out.reserve()
	if err != nil {
		return err
	}
	m := Mail{To: acct.Email, Subject: "A new device signed in to your Cadenza account", Text: codeSigninText(n, s.d.WebURL)}
	return s.mail(ctx, place, m, true, s.d.Clock.Now().Add(noticeWindow))
}

func codeSigninText(n CodeApproval, server string) string {
	where := ""
	if n.Where != "" {
		where = " from " + n.Where
	}
	approval := ""
	if n.By != "" {
		approval = " It was approved with its code on " + n.By + "."
	}
	return fmt.Sprintf("%s was signed in to your Cadenza account at %s%s.%s\n\n"+
		"If that wasn't you, sign in, open Settings → Devices, sign it out and sign out everywhere else. "+
		"Then make new recovery codes.\n", strings.Join(strings.Fields(n.Device), " "), server, where, approval)
}
