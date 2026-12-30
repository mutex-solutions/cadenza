package keyuse

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Context is what a computer pairs with.
func (s *Service) Context(c Computer) keywire.Context {
	return keywire.Context{Server: s.server, Account: string(c.Owner), Machine: c.MachineID}
}

// PairHelper names the computer's identity. It may not ask before the owner
// allows it, and never again once the owner removed it.
func (s *Service) PairHelper(ctx context.Context, m Computer, statement, sig string) (KeyState, error) {
	p, err := keywire.ParsePair([]byte(statement))
	if err == nil && len(statement) > maxStatement {
		err = keywire.ErrMalformed
	}
	if err != nil {
		return KeyState{}, unread(err)
	}
	if p.Context != s.Context(m) {
		return KeyState{}, elsewhere()
	}
	if err := signed(p.Public, keywire.PrefixPair, statement, sig); err != nil {
		return KeyState{}, err
	}
	var out KeyState
	err = s.locked(ctx, m, func(c *computer) (refused, err error) {
		// Under the lock: removing the computer takes it too.
		if machine, err := c.GetMachine(ctx, m.Owner, m.MachineID); err != nil {
			return nil, err
		} else if machine.Removed() {
			return kernel.Unauthorized("this computer was removed").WithFix("sign in again with cadenza login"), nil
		}
		if !fresh(p.At, c.now) {
			return stale(), nil
		}
		barred, err := c.KeyHelperBarred(ctx, m.Owner, keywire.Base64(p.Public))
		if err != nil {
			return nil, err
		}
		h, refused := keydomain.Pair(c.helper, barred, p, statement, sig, c.now)
		if refused != nil {
			return refused, nil
		}
		out = KeyState{State: string(h.State)}
		if err := c.SaveKeyHelper(ctx, h); err != nil {
			return nil, err
		}
		c.helper = h // with other words it may ask no more, and what was given goes
		return nil, c.settle(ctx)
	})
	return out, err
}

// Status is how the computer's pairing stands.
func (s *Service) Status(ctx context.Context, m Computer) (keywire.Status, error) {
	h, err := s.store.KeyHelper(ctx, m.Owner, m.MachineID)
	if kernel.Is(err, kernel.KindNotFound) {
		return keywire.Status{State: keywire.Unpaired}, nil
	}
	if err != nil {
		return keywire.Status{}, err
	}
	return keywire.Status{State: string(h.State), HelperID: h.ID, Round: h.Round}, nil
}

// Helpers are the account's computers with an identity, also the removed ones.
func (s *Service) Helpers(ctx context.Context, owner kernel.OwnerID) ([]HelperRow, error) {
	all, err := s.store.KeyHelpers(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]HelperRow, 0, len(all))
	for _, h := range all {
		who, err := s.whose(ctx, s.store, owner, h.MachineID)
		if err != nil {
			return nil, err
		}
		state := h.State
		if who.removed {
			state = keydomain.HelperRemoved
		}
		out = append(out, HelperRow{Machine: h.MachineID, Name: who.name, HelperID: h.ID, State: string(state), Round: h.Round,
			Statement: h.Statement, Sig: h.Sig})
	}
	return out, nil
}

// identity is what a row says of its computer.
type identity struct {
	name, id, key string
	user          string // as the computer signed it, "" if that can't be read
	removed       bool
}

func (s *Service) whose(ctx context.Context, r Repo, owner kernel.OwnerID, machineID string) (identity, error) {
	m, err := r.GetMachine(ctx, owner, machineID)
	if err != nil {
		return identity{}, err
	}
	h, err := r.KeyHelper(ctx, owner, machineID)
	if kernel.Is(err, kernel.KindNotFound) {
		return identity{name: m.Name, removed: true}, nil
	}
	if err != nil {
		return identity{}, err
	}
	p, _ := keywire.ParsePair([]byte(h.Statement))
	return identity{name: m.Name, id: h.ID, key: h.Key, user: p.User, removed: m.Removed() || h.State == keydomain.HelperRemoved}, nil
}

// Approve lets a computer ask for keys.
func (s *Service) Approve(ctx context.Context, p Person, machineID string, in Approval) (KeyState, error) {
	return s.changeHelper(ctx, Computer{p.Owner, machineID}, s.signedIn(ctx, p), func(c *computer) error {
		return c.helper.Approve(keydomain.Approval{Helper: in.Helper, Round: in.Round, Unblock: in.Unblock, SignIn: p.SignIn}, c.now)
	})
}

// Block stops a computer from asking, and ends its requests.
func (s *Service) Block(ctx context.Context, m Computer, in Pairing) (KeyState, error) {
	return s.changeHelper(ctx, m, nothingFirst, func(c *computer) error { return c.helper.Block(in.Helper, in.Round, c.now) })
}

// NoMatch is Block for a computer whose words differ from what the owner sees.
func (s *Service) NoMatch(ctx context.Context, m Computer, in Pairing) (KeyState, error) {
	return s.changeHelper(ctx, m, nothingFirst, func(c *computer) error { return c.helper.NoMatch(in.Helper, in.Round, c.now) })
}

// RemoveHelper takes the identity off a computer for good, and ends its
// requests.
func (s *Service) RemoveHelper(ctx context.Context, m Computer) (KeyState, error) {
	return s.changeHelper(ctx, m, nothingFirst, func(c *computer) error {
		c.helper.Remove(c.now)
		return nil
	})
}

// changeHelper runs the owner's change of a computer's identity, and settles
// its requests again: they depend on it.
func (s *Service) changeHelper(ctx context.Context, m Computer, first func(Repo) error, change func(c *computer) error) (KeyState, error) {
	var out KeyState
	err := s.lockedAfter(ctx, m, first, func(c *computer) (refused, err error) {
		if c.helper == nil {
			return nil, kernel.NotFound("this computer never asked to use keys")
		}
		if refused := change(c); refused != nil {
			return refused, nil
		}
		out = KeyState{State: string(c.helper.State)}
		if c.helper.State == keydomain.HelperRemoved {
			if err := c.BarKeyHelper(ctx, c.helper); err != nil {
				return nil, err
			}
		}
		if err := c.SaveKeyHelper(ctx, c.helper); err != nil {
			return nil, err
		}
		return nil, c.settle(ctx)
	})
	if err != nil {
		return KeyState{}, err
	}
	return out, nil
}
