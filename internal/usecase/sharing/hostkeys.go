package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// HostKeys lists the keys other servers publish with.
func (s *Service) HostKeys(ctx context.Context, owner kernel.OwnerID) (HostKeyList, error) {
	keys, err := s.d.Store.ListHostKeys(ctx, owner)
	if err != nil {
		return HostKeyList{}, err
	}
	out := HostKeyList{Keys: make([]HostKeyView, 0, len(keys))}
	for _, k := range keys {
		out.Keys = append(out.Keys, hostKeyView(k))
	}
	return out, nil
}

// AddHostKey makes a key for another server; the secret is shown once.
func (s *Service) AddHostKey(ctx context.Context, owner kernel.OwnerID, label string) (HostKeyOutput, error) {
	if err := s.requirePublic(); err != nil {
		return HostKeyOutput{}, err
	}
	k, secret, err := sharingdomain.NewHostKey(owner, label, s.d.Clock.Now())
	if err != nil {
		return HostKeyOutput{}, err
	}
	if err := s.d.Store.CreateHostKey(ctx, k); err != nil {
		return HostKeyOutput{}, err
	}
	return HostKeyOutput{ID: k.ID, Key: secret}, nil
}

// RemoveHostKey stops a key. The copies it made stay.
func (s *Service) RemoveHostKey(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.d.Store.DeleteHostKey(ctx, owner, id)
}

// AuthenticateHostKey finds the key a server presents. A suspended account's
// keys stop working at once, as its sessions do.
func (s *Service) AuthenticateHostKey(ctx context.Context, secret string) (*sharingdomain.HostKey, error) {
	k, err := s.d.Store.HostKeyByHash(ctx, kernel.HashSecret(secret))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this host key is not valid here").WithFix("make a new host key on this server and add it again")
	}
	if err != nil {
		return nil, err
	}
	if err := s.checkActive(k.Owner); err != nil {
		return nil, err
	}
	now := s.d.Clock.Now()
	if k.TouchDue(now) {
		if err := s.d.Store.TouchHostKey(ctx, k.ID, now); err != nil {
			return nil, err
		}
	}
	return k, nil
}

func (s *Service) suspended(owner kernel.OwnerID) bool {
	return s.d.Accounts != nil && s.d.Accounts.Suspended(owner)
}

func (s *Service) checkActive(owner kernel.OwnerID) error {
	if s.suspended(owner) {
		return kernel.Forbidden("this account is suspended").WithFix("ask the server's admins")
	}
	return nil
}
