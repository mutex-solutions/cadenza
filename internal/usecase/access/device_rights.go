package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// endRights lets a sign-in end all other devices and change all computers, or
// just those it approved.
type endRights struct {
	all    bool
	caller string
}

func (e endRights) allows(approver string) bool {
	return e.all || approver != "" && approver == e.caller
}

func rightsFor(ctx context.Context, r parentReader, p *accessdomain.Principal) (endRights, error) {
	id, _ := p.Client()
	if p.WebDevice != "" {
		return endRights{caller: id}, nil
	}
	if p.OwnSignIn {
		return endRights{all: true, caller: id}, nil
	}
	byCode, err := approvedByCode(ctx, r, p.SignIn())
	return endRights{all: !byCode, caller: id}, err
}

// mayEnd checks who approved another device or a computer, or an empty string
// for everywhere else, and answers refused if that isn't enough. The caller
// holds the account's lock until the change commits.
func mayEnd(ctx context.Context, r Repo, p *accessdomain.Principal, approver string, refused error, now time.Time) error {
	reads := &readOnce{parentReader: r}
	rights, err := rightsFor(ctx, reads, p)
	if err != nil {
		return err
	}
	if !rights.allows(approver) {
		return refused
	}
	return CheckSignIn(ctx, reads, p.SignIn(), now)
}

// errOnlyItsOwn says what to do instead. A Local server has no accounts, but
// its own computer takes the owner's password.
func errOnlyItsOwn(local bool) error {
	return kernel.Forbidden("this device can sign out only itself and devices it approved").WithFix("%s", fixOnlyItsOwn(local))
}

// errOnlyItsComputers is errOnlyItsOwn for computers and the sessions on them.
func errOnlyItsComputers(local bool) error {
	return kernel.Forbidden("this device can rename, remove or end sessions only on computers it paired").WithFix("%s", fixOnlyItsOwn(local))
}

func fixOnlyItsOwn(local bool) string {
	if local {
		return "do it from the server's own computer"
	}
	return "sign in here with a passkey or an emailed code, or do it from another device"
}

// approvedByCode reports whether the sign-in id names (Principal.SignIn), or
// one it was handed from, was approved by code. Every device of a Local
// server's web session was.
func approvedByCode(ctx context.Context, r parentReader, id string) (bool, error) {
	for hops := 0; id != "" && hops < 4; hops++ {
		if hash, ok := strings.CutPrefix(id, accessdomain.ParentWebSession); ok {
			ws, err := r.GetWebSession(ctx, hash)
			if kernel.Is(err, kernel.KindNotFound) {
				return false, nil
			}
			return err == nil && ws.DeviceID != "", err
		}
		d, err := r.GetSigninDevice(ctx, id)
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
