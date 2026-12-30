package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// RemoveDevice signs an approved device out for good; it has to ask again.
func (s *Service) RemoveDevice(ctx context.Context, p *accessdomain.Principal, id string) error {
	owner := p.Owner
	return s.deviceTx(ctx, id, func(r Repo) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		now := s.clock.Now()
		if id == p.WebDevice {
			// Removing this browser cancels its outstanding approvals but leaves
			// devices that already connected signed in.
			if err := r.RemoveTrustedDevice(ctx, owner, id, now); err != nil {
				return err
			}
			return r.CancelRequestsApprovedBy(ctx, owner, id)
		}
		if err := r.RetireTrustedDevice(ctx, owner, id, now); err != nil {
			return err
		}
		return endDeviceTree(ctx, r, p, id, now)
	})
}

// endDeviceTree signs root out with everything that hangs on it: the devices
// it approved, the apps signed in from it, and so on down, across mode changes
// and through devices already signed out. A trusted root is retired already.
// The device that asks stays, with what hangs on it. The caller holds the
// account's lock, as does a device collecting its approval.
func endDeviceTree(ctx context.Context, r Repo, p *accessdomain.Principal, root string, now time.Time) error {
	hanging, err := r.ListDeviceApprovals(ctx, p.Owner)
	if err != nil {
		return err
	}
	caller, _ := p.Client()
	seen := map[string]bool{root: true}
	gone := []string{root}
	for i := 0; i < len(gone); i++ {
		for _, child := range hanging[gone[i]] {
			if seen[child] {
				continue
			}
			seen[child] = true
			if child != caller {
				gone = append(gone, child)
			} else if err := keepCaller(ctx, r, p, now); err != nil {
				return err
			}
		}
	}
	for _, id := range gone {
		if err := r.CancelRequestsApprovedBy(ctx, p.Owner, id); err != nil {
			return err
		}
		switch {
		case !strings.HasPrefix(id, "dv_"):
			_, err = r.EndSigninDevice(ctx, p.Owner, id, now)
		case id == root:
			err = r.EndDeviceSessions(ctx, p.Owner, id, now)
		default:
			err = r.RemoveTrustedDevice(ctx, p.Owner, id, now)
			if kernel.Is(err, kernel.KindNotFound) {
				err = nil // removed before; it still connects what hangs on it
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// keepCaller detaches an app that asks from the sign-in it was handed from,
// before that one ends. One that was signed out meanwhile stays signed out.
func keepCaller(ctx context.Context, r Repo, p *accessdomain.Principal, now time.Time) error {
	if p.DeviceID == "" {
		return nil
	}
	holds, err := signInHolds(ctx, r, p.DeviceID, now)
	if err != nil || !holds {
		return err
	}
	return r.ClearSigninDeviceParent(ctx, p.Owner, p.DeviceID)
}

// Recheck the approver under the same lock as removal.
func recordLocalApproval(ctx context.Context, r Repo, p *accessdomain.Principal, d *DeviceRequest) error {
	id, _ := p.Client()
	if id == "" {
		return nil
	}
	if p.WebDevice != "" {
		by, err := r.GetTrustedDevice(ctx, id)
		if err != nil {
			return err
		}
		if by.Owner != p.Owner || by.Removed() {
			return kernel.Unauthorized("this device was removed")
		}
	} else {
		by, err := r.GetSigninDevice(ctx, id)
		if err != nil {
			return err
		}
		if by.Account != p.Owner || by.EndedAt != nil {
			return kernel.Unauthorized("this device was signed out")
		}
	}
	return r.RecordLocalApproval(ctx, d, id)
}
