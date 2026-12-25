package account

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Suspend disables an account or enables it again. A disabled account's
// keys stop at once (access.Gate), OnDisable ends them for good, and its
// public pages go offline; its content stays. The changeOther role rules
// keep an owner who can always sign in.
func (s *Service) Suspend(ctx context.Context, actor, id kernel.OwnerID, in SuspendInput) error {
	err := s.d.Store.InTx(ctx, func(r Repo) error { return s.storeSuspended(ctx, r, actor, id, in) })
	if err != nil {
		return err
	}
	return s.applySuspended(ctx, id, in.Suspended)
}

// storeSuspended is Suspend's change in r's transaction; once that is
// committed, applySuspended makes it count.
func (s *Service) storeSuspended(ctx context.Context, r Repo, actor, id kernel.OwnerID, in SuspendInput) error {
	if _, _, err := mayChange(ctx, r, actor, id); err != nil {
		return err
	}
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
}

func (s *Service) applySuspended(ctx context.Context, id kernel.OwnerID, on bool) error {
	s.setSuspended(id, on)
	if s.onDisable != nil {
		// On enable too: a sign-in or pairing that raced the disable and
		// slipped in after its cleanup ends here.
		return s.onDisable(ctx, id)
	}
	return nil
}

// OnDisable sets what runs once an account is disabled: ending its
// browsers, phones, machines and agent sessions, so enabling it again
// needs a new sign-in and new pairings. It must be safe to repeat. Set it
// before the server serves.
func (s *Service) OnDisable(f func(ctx context.Context, id kernel.OwnerID) error) { s.onDisable = f }

// SetQuota sets one account's limits under the changeOther role rules; zero
// for both goes back to the server's defaults.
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

// Totals are how many accounts the server has and the bytes they store
// together (for metrics and alerts). It reads the record of every file.
func (s *Service) Totals(ctx context.Context) (accounts, bytes int64, err error) {
	if accounts, err = s.d.Store.CountAccounts(ctx); err != nil {
		return 0, 0, err
	}
	bytes, err = s.d.Store.StoredBytes(ctx)
	return accounts, bytes, err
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
