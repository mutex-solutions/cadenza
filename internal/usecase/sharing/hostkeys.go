package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// HostKeys lists the keys other servers publish with. The key this server
// holds to publish on itself is not another server's, so it is left out.
func (s *Service) HostKeys(ctx context.Context, owner kernel.OwnerID) (HostKeyList, error) {
	keys, err := s.d.Store.ListHostKeys(ctx, owner)
	if err != nil {
		return HostKeyList{}, err
	}
	hosts, err := s.d.Store.ListShareHosts(ctx, owner)
	if err != nil {
		return HostKeyList{}, err
	}
	own := map[string]bool{}
	for i := range hosts {
		if s.isHere(hosts[i].URL) {
			own[kernel.HashSecret(hosts[i].Key)] = true
		}
	}
	out := HostKeyList{Keys: make([]HostKeyView, 0, len(keys))}
	for _, k := range keys {
		if !own[k.KeyHash] {
			out.Keys = append(out.Keys, hostKeyView(k))
		}
	}
	return out, nil
}

// AddHostKey makes a key for another server; the secret is shown once.
func (s *Service) AddHostKey(ctx context.Context, owner kernel.OwnerID, label string) (HostKeyOutput, error) {
	if err := s.requirePublic(); err != nil {
		return HostKeyOutput{}, err
	}
	k, secret, err := sharingdomain.NewHostKey(owner, textform.Compose(label), s.d.Clock.Now())
	if err != nil {
		return HostKeyOutput{}, err
	}
	err = s.d.Store.InTx(ctx, func(r Repo) error {
		if err := lockThere(ctx, r, owner); err != nil {
			return err
		}
		return r.CreateHostKey(ctx, k)
	})
	if err != nil {
		return HostKeyOutput{}, err
	}
	return HostKeyOutput{ID: k.ID, Key: secret}, nil
}

// lockThere locks owner's account to store something of theirs, and refuses one
// that was deleted. Deleting an account takes its lock too: it is gone here, or
// finds what is stored and removes it.
func lockThere(ctx context.Context, r Repo, owner kernel.OwnerID) error {
	if err := r.LockOwner(ctx, owner); err != nil {
		return err
	}
	there, err := r.HasAccount(ctx, owner)
	if err != nil {
		return err
	}
	if !there {
		return kernel.Unauthorized("this account no longer exists").WithFix("sign in again")
	}
	return nil
}

// RenameHostKey changes the name a connected server is listed under. Its key
// keeps working.
func (s *Service) RenameHostKey(ctx context.Context, owner kernel.OwnerID, id, label string) (HostKeyView, error) {
	label, err := sharingdomain.HostKeyLabel(textform.Compose(label))
	if err != nil {
		return HostKeyView{}, err
	}
	if err := s.d.Store.RenameHostKey(ctx, owner, id, label); err != nil {
		return HostKeyView{}, err
	}
	keys, err := s.d.Store.ListHostKeys(ctx, owner)
	if err != nil {
		return HostKeyView{}, err
	}
	for _, k := range keys {
		if k.ID == id {
			return hostKeyView(k), nil
		}
	}
	return HostKeyView{}, kernel.NotFound("host key %s not found", id)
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
		return nil, kernel.Unauthorized("this host key is not valid here").WithFix("on the server that sends here, open Settings → Sharing and connect this one again by code")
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
