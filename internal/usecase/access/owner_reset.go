package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// The server is stopped for a reset. End both kinds of device sign-in and
// unpair each computer in the same transaction as the password and log entry.
func (s *Service) endOwnerAccess(ctx context.Context, r Repo, b *eventlog.Batch, owner kernel.OwnerID) error {
	now := s.clock.Now()
	if err := r.ReplaceRecoveryCodes(ctx, owner, nil, now); err != nil {
		return err
	}
	if _, err := r.EndOtherSigninDevices(ctx, owner, "", now); err != nil {
		return err
	}
	// A device approved but not connected yet would sign in after the reset.
	if err := r.CancelApprovedDeviceRequests(ctx, owner); err != nil {
		return err
	}
	trusted, err := r.ListTrustedDevices(ctx, owner)
	if err != nil {
		return err
	}
	for _, d := range trusted {
		if err := r.RemoveTrustedDevice(ctx, owner, d.ID, now); err != nil {
			return err
		}
	}
	if err := r.DeleteOwnerWebSessions(ctx, owner); err != nil {
		return err
	}
	machines, err := r.ListMachines(ctx, owner)
	if err != nil {
		return err
	}
	for _, m := range machines {
		ended, err := removeMachine(ctx, r, owner, m.ID, now)
		if err != nil {
			return err
		}
		if err := appendEnded(ctx, b, r, owner, ended, now); err != nil {
			return err
		}
	}
	return r.AppendSecurity(ctx, &SecurityEntry{ID: kernel.NewID("sl"), Account: owner, At: now, Kind: LogPasswordReset, Detail: onCommandLine})
}
