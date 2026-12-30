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
		if err := r.RemoveTrustedDevice(ctx, owner, id, now); err != nil {
			return err
		}
		if id == p.WebDevice {
			// Removing this browser cancels its outstanding approvals but leaves
			// devices that already connected signed in.
			return r.CancelRequestsApprovedBy(ctx, owner, id)
		}
		return endApprovedDevices(ctx, r, p, id, now)
	})
}

// endApprovedDevices follows approvals across mode changes and through
// devices already signed out. The caller holds the account lock, as does
// a device collecting its approval.
func endApprovedDevices(ctx context.Context, r Repo, p *accessdomain.Principal, root string, now time.Time) error {
	owner := p.Owner
	children, err := r.ListDeviceApprovals(ctx, owner)
	if err != nil {
		return err
	}
	// Stop at the device asking, leaving its approvals intact too.
	caller, _ := p.Client()
	seen := map[string]bool{root: true, caller: true}
	queue := []string{root}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if err := r.CancelRequestsApprovedBy(ctx, owner, id); err != nil {
			return err
		}
		for _, child := range children[id] {
			if seen[child] {
				continue
			}
			seen[child] = true
			queue = append(queue, child)
			if strings.HasPrefix(child, "dv_") {
				if err := r.RemoveTrustedDevice(ctx, owner, child, now); err != nil && !kernel.Is(err, kernel.KindNotFound) {
					return err
				}
			} else if _, err := r.EndSigninDevice(ctx, owner, child, now); err != nil {
				return err
			}
		}
	}
	return nil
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
