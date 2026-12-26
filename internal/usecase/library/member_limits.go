package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// What one invited person may add to one owner's artifacts.
const (
	// MemberVersions is how many versions in a minute.
	MemberVersions = kernel.VersionsPerMinute
	// MemberBytes counts version text and files new to the owner per UTC day.
	// Comment text never counts, whether written by a person or their agent.
	MemberBytes = kernel.SharedBytesPerDay
)

// MemberUse is what an invited person added in some time.
type MemberUse struct{ Bytes, Versions, Comments int64 }

// MemberUses counts what invited people add.
type MemberUses interface {
	// AddMemberUse adds to what x's caller added to the owner's artifacts in
	// this day and this minute, and returns both sums. It forgets the days and
	// minutes before. Comments use their own minute counter, returned only
	// when adding comments. The caller holds the person's lock (LockBoth).
	AddMemberUse(ctx context.Context, x Reach, at time.Time, add MemberUse) (day, minute MemberUse, err error)
	// AddFile is SaveFile, and says whether the record is new.
	AddFile(ctx context.Context, f *files.Record) (added bool, err error)
}

// countVersion counts a version with this text against what its author may
// still add; the owner may add any number.
func (s *Service) countVersion(ctx context.Context, r Repo, x Reach, body string, now time.Time) error {
	return s.countUse(ctx, r, x, MemberUse{Bytes: int64(len(body)), Versions: 1}, now)
}

// countUse refuses what goes over a limit: the transaction it is part of is
// undone with it, so nothing refused is counted or stored.
func (s *Service) countUse(ctx context.Context, r Repo, x Reach, add MemberUse, now time.Time) error {
	if x.Owned() || add == (MemberUse{}) {
		return nil
	}
	day, minute, err := r.AddMemberUse(ctx, x, now, add)
	if err != nil {
		return err
	}
	limits := s.limits(x.Caller())
	if (limits.VersionsPerMinute > 0 && minute.Versions > int64(limits.VersionsPerMinute)) ||
		(limits.CommentsPerMinute > 0 && minute.Comments > int64(limits.CommentsPerMinute)) {
		return kernel.RateLimited(now.Truncate(time.Minute).Add(time.Minute).Sub(now))
	}
	if limit := limits.SharedBytesPerDay; limit > 0 && day.Bytes > limit {
		return kernel.Invalid("you can add %d MB of text and files a day to what somebody shares with you", limit>>20).
			WithReason(kernel.ReasonTooMany).WithFix("go on tomorrow, or ask the owner to add it")
	}
	return nil
}

// metered passes records on and adds up the size of those that are the
// owner's: files that were not theirs before.
type metered struct {
	files.Recorder
	uses  MemberUses
	owner kernel.OwnerID
	bytes int64
}

func (m *metered) SaveFile(ctx context.Context, f *files.Record) error {
	if f.Owner != m.owner {
		return m.Recorder.SaveFile(ctx, f)
	}
	// Another save may have brought the file since this one was prepared.
	added, err := m.uses.AddFile(ctx, f)
	if added {
		m.bytes += f.Size
	}
	return err
}
