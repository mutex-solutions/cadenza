package keyuse

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Context is what the helper on the agent's computer is paired with.
func (s *Service) Context(a Agent) keywire.Context {
	return keywire.Context{Server: s.server, Account: string(a.Owner), Machine: a.MachineID}
}

// PairHelper names the helper of the agent's computer. It may not ask before
// the owner allows it.
func (s *Service) PairHelper(ctx context.Context, a Agent, statement, sig string) (Warned, error) {
	p, err := keywire.ParsePair([]byte(statement))
	if err == nil && len(statement) > maxStatement {
		err = keywire.ErrMalformed
	}
	if err != nil {
		return Warned{}, unread(err)
	}
	if p.Context != s.Context(a) {
		return Warned{}, elsewhere()
	}
	if err := signed(p.Public, keywire.PrefixPair, statement, sig); err != nil {
		return Warned{}, err
	}
	var out Warned
	err = s.locked(ctx, a.Owner, a.MachineID, func(c *computer) (refused, err error) {
		if err := c.sessionLive(ctx, a); err != nil {
			return nil, err
		}
		if !fresh(p.At, c.now) {
			return stale(), nil
		}
		h, refused := keydomain.Pair(c.helper, a.Owner, p, statement, sig, c.now)
		if refused != nil {
			return refused, nil
		}
		c.helper = h
		out = Warned{State: string(h.State), Warned: h.Warned}
		return nil, c.save(ctx)
	})
	return out, err
}

// Helpers are the account's computers with a helper, also the removed ones.
func (s *Service) Helpers(ctx context.Context, owner kernel.OwnerID) ([]HelperRow, error) {
	all, err := s.store.KeyHelpers(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]HelperRow, 0, len(all))
	for _, h := range all {
		m, err := s.store.GetMachine(ctx, owner, h.MachineID)
		if err != nil {
			return nil, err
		}
		state := h.State
		if m.Removed() {
			state = keydomain.HelperRemoved // for good, so its helper can't ask either
		}
		out = append(out, HelperRow{Machine: h.MachineID, Name: m.Name, State: string(state), Round: h.Round, Warned: h.Warned,
			Statement: h.Statement, Sig: h.Sig})
	}
	return out, nil
}

// Approve lets a computer's helper ask for keys. That helper's open requests
// show the warning from then on, unless theirs is stronger.
func (s *Service) Approve(ctx context.Context, p Person, machineID string, in Approval) (Warned, error) {
	var out Warned
	err := s.changeHelper(ctx, p.Owner, machineID, func(c *computer) error {
		if err := c.helper.Approve(keydomain.Approval{Helper: in.Helper, Round: in.Round, Warn: in.Warn, Unblock: in.Unblock, SignIn: p.SignIn}, c.now); err != nil {
			return err
		}
		for _, q := range c.open {
			if q.Key == c.helper.Key { // a removed helper may still be ending one
				q.Warned = keywire.Strongest(q.Warned, c.helper.Warned)
			}
		}
		out = Warned{State: string(c.helper.State), Warned: c.helper.Warned}
		return nil
	})
	return out, err
}

// Block stops a computer's helper from asking, and ends its requests.
func (s *Service) Block(ctx context.Context, owner kernel.OwnerID, machineID, helper string) (state string, err error) {
	err = s.changeHelper(ctx, owner, machineID, func(c *computer) error {
		state = string(keydomain.HelperBlocked)
		return c.helper.Block(helper, c.now)
	})
	return state, err
}

// RemoveHelper takes the helper off a computer, and ends its requests.
func (s *Service) RemoveHelper(ctx context.Context, owner kernel.OwnerID, machineID string) (state string, err error) {
	err = s.changeHelper(ctx, owner, machineID, func(c *computer) error {
		state = string(keydomain.HelperRemoved)
		c.helper.Remove(c.now)
		return nil
	})
	return state, err
}

// changeHelper runs the owner's change of a computer's helper, and settles
// its requests again: they depend on it.
func (s *Service) changeHelper(ctx context.Context, owner kernel.OwnerID, machineID string, change func(c *computer) error) error {
	return s.locked(ctx, owner, machineID, func(c *computer) (refused, err error) {
		if c.helper == nil {
			return nil, kernel.NotFound("no helper on this computer")
		}
		if refused := change(c); refused != nil {
			return refused, nil
		}
		if _, err := c.settle(ctx); err != nil {
			return nil, err
		}
		return nil, c.save(ctx)
	})
}
