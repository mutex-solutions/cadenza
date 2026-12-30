package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// prefixTrusted starts the id of every device approved in Local mode.
const prefixTrusted = "dv_"

// mayCollect answers for both modes whether d, approved and not collected, may
// have its sign-in now: it was approved in the mode the server is in, the
// account isn't suspended, and whoever approved it is still signed in. The
// server console never signs out. The caller holds the account's lock, as does
// everything that ends a sign-in, so the answer stays true until it commits.
//
// by is the signed-in device that approved it; nil for the console and for a
// device approved in Local mode. A refusal is an Unauthorized error.
func (s *Service) mayCollect(ctx context.Context, r Repo, d *DeviceRequest, local bool, now time.Time) (by *accessdomain.Device, err error) {
	if local == (d.ApprovedBy != "") {
		return nil, errSignedOut() // approved before the server changed its mode
	}
	if err := s.checkGate(d.Owner); err != nil {
		return nil, errSignedOut()
	}
	id := d.ApprovedBy
	if local {
		if id, err = r.LocalApprover(ctx, d.DeviceID); err != nil || id == "" {
			return nil, err
		}
	}
	return approverSignedIn(ctx, r, d.Owner, id, now)
}

// approverSignedIn refuses an approver, named as Principal.Client does, that
// is not signed in to owner's account any more. It returns a signed-in device,
// and nil for one approved in Local mode.
func approverSignedIn(ctx context.Context, r Repo, owner kernel.OwnerID, id string, now time.Time) (*accessdomain.Device, error) {
	if strings.HasPrefix(id, prefixTrusted) {
		in, err := r.TrustedDeviceSignedIn(ctx, owner, id, now)
		if err == nil && !in {
			err = errSignedOut()
		}
		return nil, err
	}
	d, err := r.GetSigninDevice(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && d.Account != owner {
		return nil, errSignedOut()
	}
	if err != nil {
		return nil, err
	}
	if !d.SignedIn(now) {
		return nil, errSignedOut()
	}
	return d, parentSignedIn(ctx, r, d, now)
}
