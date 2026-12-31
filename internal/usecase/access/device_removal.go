package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// RemoveDevice signs an approved device out for good; it has to ask again. It
// is the caller's own, or another that it may sign out (mayEnd).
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
			return r.RemoveTrustedDevice(ctx, owner, id, now)
		}
		// Before the caller hears what it may not do: a device that isn't there is not found.
		if d, err := r.GetTrustedDevice(ctx, id); err != nil || d.Owner != owner || d.Removed() {
			if err != nil && !kernel.Is(err, kernel.KindNotFound) {
				return err
			}
			return kernel.NotFound("no device %s", id)
		}
		by, err := r.LocalApprover(ctx, id)
		if err != nil {
			return err
		}
		if err := mayEnd(ctx, r, p, by, errOnlyItsOwn(s.isLocal()), now); err != nil {
			return err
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
		switch {
		case !strings.HasPrefix(id, prefixTrusted):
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
