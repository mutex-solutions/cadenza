package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// parentReader reads the sign-ins an app device can be handed from.
type parentReader interface {
	GetSigninDevice(ctx context.Context, id string) (*accessdomain.Device, error)
	GetWebSession(ctx context.Context, tokenHash string) (*accessdomain.WebSession, error)
}

// appParent is the sign-in p holds, for an app device handed from it: a
// browser device, or a Local-mode device's web session. An app can't hand
// its own sign-in on, and the console has none to hand.
func appParent(ctx context.Context, r parentReader, p *accessdomain.Principal) (*accessdomain.Device, string, error) {
	switch {
	case p.DeviceID != "":
		d, err := r.GetSigninDevice(ctx, p.DeviceID)
		if err != nil {
			return nil, "", err
		}
		if d.Kind == accessdomain.DeviceApp {
			return nil, "", kernel.Forbidden("an app can't sign another app in").WithFix("sign in to the app from a browser")
		}
		if d.ApprovedBy != "" {
			// Its sign-in ends with the approver's; an app handed it would not.
			return nil, "", kernel.Forbidden("a browser approved by code can't sign an app in").
				WithFix("sign in to this browser with a passkey or an emailed code, or connect the app with its own code")
		}
		return d, d.ID, nil
	case p.WebSession != "":
		return nil, accessdomain.ParentWebSession + p.WebSession, nil
	}
	return nil, "", kernel.Forbidden("this key can't sign an app in").WithFix("sign in to the app from a browser")
}

// parentSignedIn requires a live Local web session or a browser that was
// neither signed out nor removed. The browser may have expired: the app
// keeps its own clock, including its SSO idle limit and inherited deadline.
func parentSignedIn(ctx context.Context, r parentReader, d *accessdomain.Device, now time.Time) error {
	if d.Parent == "" {
		return nil
	}
	if hash, ok := strings.CutPrefix(d.Parent, accessdomain.ParentWebSession); ok {
		ws, err := r.GetWebSession(ctx, hash)
		if kernel.Is(err, kernel.KindNotFound) || (err == nil && !now.Before(ws.ExpiresAt)) {
			return errParentEnded()
		}
		return err
	}
	parent, err := r.GetSigninDevice(ctx, d.Parent)
	if kernel.Is(err, kernel.KindNotFound) || (err == nil && parent.EndedAt != nil) {
		return errParentEnded()
	}
	return err
}

func errParentEnded() error {
	return kernel.Unauthorized("the device this app was signed in from was signed out").WithFix("sign in to the app again")
}
