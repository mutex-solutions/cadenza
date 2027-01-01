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
	// in its own, holds the lock mayChange takes: it is stored before, or
	// refused after.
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
		// Changes of one account's limits, and its deletion, follow each other:
		// mayChange locks it.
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

// Usage is what an account stores against its limits. Templates and blocks
// are left out, as they take nothing from the room of its files (allowBeside).
func (s *Service) Usage(ctx context.Context, id kernel.OwnerID) (Usage, error) {
	u, err := s.usage(ctx, id)
	if err != nil {
		return Usage{}, err
	}
	return s.againstLimits(id, u), nil
}

// againstLimits is u without the templates and blocks, with the account's limits.
func (s *Service) againstLimits(id kernel.OwnerID, u Usage) Usage {
	q := s.Limits(id)
	u.Bytes, u.Definitions, u.KeptBytes = u.Bytes-u.Definitions, 0, 0
	u.MaxArtifacts, u.MaxBytes = q.MaxArtifacts, q.MaxBytes
	return u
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
	return s.AllowAfter(ctx, id, 0, add)
}

// AllowAfter is AllowBytes for files that go in after others of the same
// change: those have before bytes, are on record, and nothing uses them yet.
func (s *Service) AllowAfter(ctx context.Context, id kernel.OwnerID, before, add int64) error {
	return s.allowFiles(ctx, id, before, add, func(u Usage) error {
		return s.allowBeside(id, u, Usage{Bytes: before + add})
	})
}

// AllowKept refuses files that are stored and that nothing uses yet, such as
// one that is only looked at. They have a limit of their own, as large as the
// storage limit, and take no room of what is used (files.Quota).
func (s *Service) AllowKept(ctx context.Context, id kernel.OwnerID, add int64) error {
	return s.allowFiles(ctx, id, 0, add, func(u Usage) error {
		if most := s.StorageLimit(id); add > most-u.KeptBytes {
			return noRoomKept(u.KeptBytes, most)
		}
		return nil
	})
}

// allowFiles asks check, unless there is no limit or everything stored fits
// under it together: then no part is over, and which files are used needn't be known.
// check gets what the account used without the before bytes of this change.
func (s *Service) allowFiles(ctx context.Context, id kernel.OwnerID, before, add int64, check func(Usage) error) error {
	limit := s.StorageLimit(id)
	if limit <= 0 {
		return nil
	}
	most, err := s.d.Store.MostBytes(ctx, id)
	if err != nil || add <= limit-most {
		return err
	}
	change, _ := ctx.Value(changeKey{}).(*changeRoom)
	if change.fits(most-before, check) {
		return nil
	}
	u, err := s.usage(ctx, id)
	if err != nil {
		return err
	}
	u.KeptBytes -= before
	if change != nil {
		*change = changeRoom{read: true, most: most - before, used: u}
	}
	return check(u)
}

// allowBeside refuses what would take an account that stores u over its limits.
// Of add.Bytes, the files and texts are held to the storage limit without the
// templates and blocks; add.Definitions as a new version of one is (AllowDefinition),
// beside all that counts now. Once the files nothing uses fill their own
// limit, no new file goes in: it could be left like them.
func (s *Service) allowBeside(id kernel.OwnerID, u, add Usage) error {
	q := s.Limits(id)
	if q.MaxBytes > 0 && add.Bytes-add.Definitions > q.MaxBytes-(u.Bytes-u.Definitions) {
		return noRoom(u.Bytes-u.Definitions, q.MaxBytes)
	}
	if q.MaxBytes > 0 && add.Bytes > add.Definitions && u.KeptBytes >= q.MaxBytes {
		return noRoomKept(u.KeptBytes, q.MaxBytes)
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
// (allowBeside), so an account whose templates take it over can still use them.
func (s *Service) AllowDefinition(id kernel.OwnerID, used, add int64) error {
	if most := s.StorageLimit(id); most > 0 && add > most-used {
		return noRoom(used, most)
	}
	return nil
}

func noRoom(used, most int64) error {
	return kernel.Forbidden("this would exceed the storage limit: %s", storageUsage(used, most)).
		WithFix("delete artifacts you no longer need. Deleted artifacts count for 7 more days")
}

func noRoomKept(used, most int64) error {
	return kernel.Forbidden("files that aren't in use have reached their own limit: %s", storageUsage(used, most)).
		WithFix("ask your admin for more storage")
}
