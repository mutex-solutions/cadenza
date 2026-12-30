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
	// Whatever this account is storing in somebody else's artifact, or others
	// in its own, holds this lock: it is stored before, or refused after.
	if err := r.LockOwner(ctx, id); err != nil {
		return err
	}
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
	if in.Suspended { // what it handled goes back to the other admins
		if err := r.ReleaseAccountReports(ctx, id); err != nil {
			return err
		}
	}
	return s.log(ctx, r, actor, action, string(id), clip(in.Reason, maxReason))
}

// applySuspended makes the stored change to on count: requests are refused or
// not from now on, and the account's sign-ins end.
func (s *Service) applySuspended(ctx context.Context, id kernel.OwnerID, on bool) error {
	s.readSuspended(ctx, id, on)
	// On enable too: a sign-in or pairing that raced the disable and
	// slipped in after its cleanup ends here.
	return s.endSignIns(ctx, id)
}

// readSuspended keeps in memory whether the account is suspended, as stored
// now: another admin may have changed it since the caller did. Reads follow
// each other, so the last one has the last change. If the account can't be
// read, the caller's own change, stored, counts.
func (s *Service) readSuspended(ctx context.Context, id kernel.OwnerID, stored bool) {
	s.rereading.Lock()
	defer s.rereading.Unlock()
	if a, err := s.d.Store.GetAccount(context.WithoutCancel(ctx), id); err == nil {
		stored = a.Suspended()
	} else {
		s.d.Log.ErrorContext(ctx, "an account could not be read after its suspension changed", "account", id, "suspended", stored, "error", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if stored {
		s.suspended[id] = true
	} else {
		delete(s.suspended, id)
	}
}

// endSignIns ends the account's sign-ins, and remembers it when that fails.
func (s *Service) endSignIns(ctx context.Context, id kernel.OwnerID) error {
	if s.onDisable == nil {
		return nil
	}
	err := s.onDisable(ctx, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.unended[id] = true
	} else {
		delete(s.unended, id)
	}
	return err
}

// endLeftSignIns ends the sign-ins of a suspended account if that failed
// before. Of two calls at once one does it.
func (s *Service) endLeftSignIns(ctx context.Context, id kernel.OwnerID) error {
	s.mu.Lock()
	left := s.suspended[id] && s.unended[id]
	if left {
		delete(s.unended, id)
	}
	s.mu.Unlock()
	if !left {
		return nil
	}
	return s.endSignIns(ctx, id)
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
	err := s.d.Store.InTx(ctx, func(r Repo) error {
		// Changes of one account's limits, and its deletion, follow each other.
		if err := r.LockOwner(ctx, id); err != nil {
			return err
		}
		if _, _, err := mayChange(ctx, r, actor, id); err != nil {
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
	if err != nil {
		return err
	}
	s.readQuota(ctx, id, q)
	return nil
}

// readQuota keeps in memory the account's limits as stored now, as
// readSuspended does for its suspension: another admin may have changed them
// since the caller did. If they can't be read, the caller's own count.
func (s *Service) readQuota(ctx context.Context, id kernel.OwnerID, stored Quota) {
	s.rereading.Lock()
	defer s.rereading.Unlock()
	if q, err := s.d.Store.QuotaFor(context.WithoutCancel(ctx), id); err == nil {
		stored = q
	} else {
		s.d.Log.ErrorContext(ctx, "an account's limits could not be read after they changed", "account", id, "error", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if stored == (Quota{}) {
		delete(s.quotas, id)
	} else {
		s.quotas[id] = stored
	}
}

// Limits answers from memory, including within another service's transaction.
func (s *Service) Limits(id kernel.OwnerID) kernel.AccountLimits {
	l := kernel.DefaultLimits(s.d.Config.FairUseOff)
	if s.FairUse() {
		l.InvitesPerDay = s.d.Config.InvitesPerDay
	}
	s.mu.RLock()
	q, ok := s.quotas[id]
	s.mu.RUnlock()
	if !ok {
		q = s.d.Config.DefaultQuota
	}
	l.MaxArtifacts, l.MaxBytes = q.MaxArtifacts, q.MaxBytes
	return l
}

// StorageLimit is the most bytes the account may store; 0 for no limit
// (files.Quota).
func (s *Service) StorageLimit(id kernel.OwnerID) int64 { return s.Limits(id).MaxBytes }

// Usage is what an account stores against its limits.
func (s *Service) Usage(ctx context.Context, id kernel.OwnerID) (Usage, error) {
	u, err := s.d.Store.Usage(ctx, id)
	if err != nil {
		return Usage{}, err
	}
	q := s.Limits(id)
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
	return s.allowUsage(ctx, s.d.Store, id, Usage{Bytes: add})
}

// allowUsage refuses what would take the account over its limits. Of
// add.Bytes, the files and texts are held to the storage limit without the
// templates and blocks; add.Definitions as a new version of one is (AllowDefinition),
// beside all that is stored now.
func (s *Service) allowUsage(ctx context.Context, r Repo, id kernel.OwnerID, add Usage) error {
	q := s.Limits(id)
	checkPlaces := q.MaxArtifacts > 0 && add.Artifacts > 0
	if q.MaxBytes <= 0 && !checkPlaces {
		return nil
	}
	u, err := r.Usage(ctx, id)
	if err != nil {
		return err
	}
	return s.allowBeside(id, u, add)
}

// allowBeside is allowUsage for an account that stores u.
func (s *Service) allowBeside(id kernel.OwnerID, u, add Usage) error {
	q := s.Limits(id)
	if q.MaxBytes > 0 && add.Bytes-add.Definitions > q.MaxBytes-(u.Bytes-u.Definitions) {
		return noRoom(u.Bytes, q.MaxBytes)
	}
	if add.Definitions > 0 {
		if err := s.AllowDefinition(id, u.Bytes, add.Definitions); err != nil {
			return err
		}
	}
	if q.MaxArtifacts > 0 && add.Artifacts > 0 && add.Artifacts > q.MaxArtifacts-u.Artifacts {
		return kernel.Forbidden("this import would exceed the artifact limit: %s", kernel.ArtifactUsage(u.Artifacts, q.MaxArtifacts)).
			WithFix("delete artifacts you no longer need, then try again")
	}
	return nil
}

// AllowDefinition refuses a new version of a template or block, of add bytes,
// that would take the account over its storage limit (catalog.Quota). used is
// all it stores. Files are held to the limit without the definitions
// (allowUsage), so an account whose templates take it over can still use them.
func (s *Service) AllowDefinition(id kernel.OwnerID, used, add int64) error {
	if most := s.StorageLimit(id); most > 0 && add > most-used {
		return noRoom(used, most)
	}
	return nil
}

func noRoom(used, most int64) error {
	return kernel.Forbidden("this would exceed the storage limit: %s", storageUsage(used, most)).
		WithFix("delete artifacts you no longer need, then try again")
}
