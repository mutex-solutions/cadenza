package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// PairApproveAs is a person accepting a code typed into the app. The machine
// keeps which of their devices that was.
func (s *Service) PairApproveAs(ctx context.Context, p *accessdomain.Principal, code, name string) (PairApproveOutput, error) {
	by, _ := p.Client()
	return s.pairApprove(ctx, p.Owner, by, code, name)
}

// PairApprove is PairApproveAs with no device, for the server's own tools.
func (s *Service) PairApprove(ctx context.Context, owner kernel.OwnerID, code, name string) (PairApproveOutput, error) {
	return s.pairApprove(ctx, owner, "", code, name)
}

// PairPoll is the CLI checking on its pairing. The machine key is returned on
// the first poll after approval and never again.
func (s *Service) PairPoll(ctx context.Context, pairID, secret string) (PairPollOutput, error) {
	var out PairPollOutput
	err := s.store.InTx(ctx, func(r Repo) error {
		p, err := r.GetPairing(ctx, pairID)
		if err != nil {
			return err
		}
		if !kernel.SecretEqual(p.SecretHash, kernel.HashSecret(secret)) {
			return kernel.Forbidden("wrong pairing secret")
		}
		now := s.clock.Now()
		switch {
		case p.Status == accessdomain.PairingClaimed:
			return kernel.Conflict("this pairing was already used").WithFix("run `cadenza login` again")
		case p.Status == accessdomain.PairingPending && p.Expired(now):
			out.Status = PairExpired
			return nil
		case p.Status == accessdomain.PairingPending:
			out.Status = PairPending
			return nil
		}
		key := kernel.NewSecret(accessdomain.PrefixMachine)
		if err := r.SetMachineKey(ctx, p.Owner, p.MachineID, kernel.HashSecret(key)); err != nil {
			return err
		}
		p.Status = accessdomain.PairingClaimed
		if err := r.UpdatePairing(ctx, p, accessdomain.PairingApproved); err != nil {
			return err
		}
		out = PairPollOutput{Status: PairApproved, MachineID: p.MachineID, MachineName: p.MachineName, MachineKey: key}
		return nil
	})
	return out, err
}
