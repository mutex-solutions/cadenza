package account

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Suspend disables an account or enables it again. A disabled account's
// sign-ins, machine and session keys stop at once (access.Gate), the hook
// set with OnDisable ends them for good, and its public pages go offline
// (share hosts check Suspended). Its content stays. Nobody disables the
// owner or themselves, and only the owner disables an admin, so the server
// always keeps an owner who can sign in.
func (s *Service) Suspend(ctx context.Context, actor, id kernel.OwnerID, in SuspendInput) error {
	err := s.changeOther(ctx, actor, id, func(r Repo, _, _ *Account) error {
		var at = s.d.Clock.Now()
		atp := &at
		action := "suspend"
		if !in.Suspended {
			atp, action = nil, "unsuspend"
		}
		if ok, err := r.SetSuspended(ctx, id, atp); err != nil || !ok {
			return orOwner(err, ok)
		}
		return s.log(ctx, r, actor, action, string(id), clip(in.Reason, maxReason))
	})
	if err != nil {
		return err
	}
	s.setSuspended(id, in.Suspended)
	if s.onDisable != nil {
		// On enable too: a sign-in or pairing that raced the disable and
		// slipped in after its cleanup ends now (review of #212).
		return s.onDisable(ctx, id)
	}
	return nil
}

// OnDisable sets what runs once an account is disabled: ending its
// browsers, phones, machines and agent sessions, so enabling it again
// needs a new sign-in and new pairings. It must be safe to repeat. Set it
// before the server serves.
func (s *Service) OnDisable(f func(ctx context.Context, id kernel.OwnerID) error) { s.onDisable = f }

// SetQuota sets one account's limits; zero for both goes back to the
// server's defaults. Like any change to another account, admins set
// members' limits, only the owner sets an admin's, and nobody sets the
// owner's or their own.
func (s *Service) SetQuota(ctx context.Context, actor, id kernel.OwnerID, in QuotaInput) error {
	if in.MaxArtifacts < 0 || in.MaxBytes < 0 {
		return kernel.Invalid("limits are 0 (the default) or more")
	}
	q := Quota(in)
	err := s.changeOther(ctx, actor, id, func(r Repo, _, _ *Account) error {
		var err error
		if q == (Quota{}) {
			err = r.DeleteQuota(ctx, id)
		} else {
			err = r.SetQuota(ctx, id, q, s.d.Clock.Now())
		}
		if err != nil {
			return err
		}
		return s.log(ctx, r, actor, "quota", string(id), fmt.Sprintf("artifacts %d, bytes %d", in.MaxArtifacts, in.MaxBytes))
	})
	if err == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if q == (Quota{}) {
			delete(s.quotas, id)
		} else {
			s.quotas[id] = q
		}
	}
	return err
}

// quota is an account's limits: its own where set, else the defaults. It
// reads memory only.
func (s *Service) quota(id kernel.OwnerID) Quota {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if q, ok := s.quotas[id]; ok {
		return q
	}
	return s.d.Config.DefaultQuota
}

// ArtifactLimit is the most artifacts the account may have; 0 for no limit
// (library.Quota).
func (s *Service) ArtifactLimit(id kernel.OwnerID) int64 { return s.quota(id).MaxArtifacts }

// Usage is what an account stores against its limits.
func (s *Service) Usage(ctx context.Context, id kernel.OwnerID) (Usage, error) {
	u, err := s.d.Store.Usage(ctx, id)
	if err != nil {
		return Usage{}, err
	}
	q := s.quota(id)
	u.MaxArtifacts, u.MaxBytes = q.MaxArtifacts, q.MaxBytes
	return u, nil
}

// AllowBytes refuses new files that would take the account over its storage
// limit (files.Quota). Without a limit it reads nothing.
func (s *Service) AllowBytes(ctx context.Context, id kernel.OwnerID, add int64) error {
	q := s.quota(id)
	if q.MaxBytes <= 0 {
		return nil
	}
	u, err := s.d.Store.Usage(ctx, id)
	if err != nil {
		return err
	}
	if u.Bytes+add > q.MaxBytes {
		return kernel.Forbidden("this account has reached its storage limit of %d MB", q.MaxBytes>>20).
			WithFix("delete files you no longer need, or ask the server's admins for more")
	}
	return nil
}

// allowArtifacts refuses adding n artifacts over the account's limit.
func (s *Service) allowArtifacts(ctx context.Context, id kernel.OwnerID, n int64) error {
	limit := s.quota(id).MaxArtifacts
	if limit <= 0 || n == 0 {
		return nil
	}
	u, err := s.d.Store.Usage(ctx, id)
	if err != nil {
		return err
	}
	if u.Artifacts+n > limit {
		return kernel.Forbidden("this account's limit is %d artifacts", limit).
			WithFix("ask the server's admins for more, or import into another account")
	}
	return nil
}
