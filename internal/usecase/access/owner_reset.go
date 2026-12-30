package access

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// The server is stopped for a reset. End both kinds of device sign-in and
// unpair each computer in the same transaction as the password and log entry.
func (s *Service) endOwnerAccess(ctx context.Context, r Repo, b *eventlog.Batch, owner kernel.OwnerID) error {
	now := s.clock.Now()
	// All computers first and by id, as everything that locks several: ending
	// the sign-ins below locks those with a key, out of that order.
	machines, err := r.ListMachines(ctx, owner)
	if err != nil {
		return err
	}
	slices.SortFunc(machines, func(a, b MachineRow) int { return strings.Compare(a.ID, b.ID) })
	for _, m := range machines {
		if err := r.LockRequests(ctx, owner, m.ID); err != nil {
			return err
		}
	}
	if err := r.ReplaceRecoveryCodes(ctx, owner, nil, now); err != nil {
		return err
	}
	if _, err := r.EndOtherSigninDevices(ctx, owner, "", now); err != nil {
		return err
	}
	if err := endStartedSignins(ctx, r, owner, now); err != nil {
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
	if err := r.DeleteOwnerWebSessions(ctx, owner, now); err != nil {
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

// endStartedSignins ends the sign-ins of owner that were started and not
// finished: emailed codes and links, and company sign-ins. Whose a company
// sign-in is shows only once the provider answers, so everybody's end; the
// others start theirs again.
func endStartedSignins(ctx context.Context, r Repo, owner kernel.OwnerID, now time.Time) error {
	if err := r.EndAccountEmailCodes(ctx, owner, now); err != nil {
		return err
	}
	return r.DeleteSteps(ctx, StepSSO)
}
