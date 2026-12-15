package account

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Suspend stops an account or lets it in again. A suspended account's
// sign-ins, machine and session keys stop at once (access.Gate) and its
// public pages go offline (share hosts check Suspended). Nothing is deleted.
func (s *Service) Suspend(ctx context.Context, actor, id kernel.OwnerID, in spec.AccountSuspendInput) error {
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
	if err == nil {
		s.setSuspended(id, in.Suspended)
	}
	return err
}

// SetQuota sets one account's limits; zero for both goes back to the
// server's defaults.
func (s *Service) SetQuota(ctx context.Context, actor, id kernel.OwnerID, in spec.AccountQuotaInput) error {
	if in.MaxArtifacts < 0 || in.MaxBytes < 0 {
		return kernel.Invalid("limits are 0 (the default) or more")
	}
	q := Quota{MaxArtifacts: in.MaxArtifacts, MaxBytes: in.MaxBytes}
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		if _, err := r.GetAccount(ctx, id); err != nil {
			return err
		}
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
func (s *Service) Usage(ctx context.Context, id kernel.OwnerID) (spec.Usage, error) {
	u, err := s.d.Store.Usage(ctx, id)
	if err != nil {
		return spec.Usage{}, err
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
