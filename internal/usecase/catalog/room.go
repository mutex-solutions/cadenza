package catalog

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	maxVersions = 50  // that an agent may bring a name to, and that the owner may have chosen
	maxNames    = 200 // of each kind
	// maxNamesEver counts removed names too: pages made with them still need
	// their versions, so they stay stored.
	maxNamesEver = 1000
)

// full says whether a name takes no more versions. An agent's proposals that
// were never in use don't count for the owner, who could not add any after
// an agent proposed too many.
func full(rows []catalogdomain.Stored, next int, agent bool) bool {
	if agent {
		return next > maxVersions
	}
	n := 0
	for _, v := range rows {
		if chosen(v) {
			n++
		}
	}
	return n >= maxVersions
}

func headForSave(ctx context.Context, w catalogdomain.CatalogReader, owner kernel.OwnerID, e Entry, created int64) (catalogdomain.Head, error) {
	heads, err := w.Heads(ctx, owner)
	if err != nil {
		return catalogdomain.Head{}, err
	}
	h := catalogdomain.Head{Kind: e.Kind, Name: e.Name, Created: created}
	n, ever := 0, 0
	for _, v := range heads {
		if v.Kind == e.Kind && !builtin(v.Kind, v.Name) {
			ever++
			if v.Deleted == 0 {
				n++
			}
		}
		if v.Name == e.Name {
			if v.Kind != e.Kind {
				if v.Deleted != 0 {
					return catalogdomain.Head{}, kernel.Conflict("choose another name: %s is a %s you deleted", v.Name, v.Kind)
				}
				return catalogdomain.Head{}, kernel.Conflict("choose another name: %s is a %s", v.Name, v.Kind)
			}
			h = v
		}
	}
	if h.Use == 0 && n >= maxNames {
		return catalogdomain.Head{}, noRoom()
	}
	if h.Use == 0 && ever >= maxNamesEver {
		return catalogdomain.Head{}, kernel.Invalid("an account can have %d names of each kind, with the ones removed", maxNamesEver).WithFix("add a version to a name you have")
	}
	return h, nil
}

func noRoom() error {
	return kernel.Invalid("keep at most %d names of each kind", maxNames).WithFix("remove one in Templates first")
}

// roomToReturn refuses to put a removed name in use again when that would be
// one name too many, as adding it would be. Any other change needs no room.
func roomToReturn(ctx context.Context, w catalogdomain.CatalogReader, owner kernel.OwnerID, before, after catalogdomain.Head) error {
	if before.Deleted == 0 || after.Deleted != 0 {
		return nil
	}
	heads, err := w.Heads(ctx, owner)
	if err != nil {
		return err
	}
	n := 0
	for _, v := range heads {
		if v.Kind == after.Kind && v.Deleted == 0 && !builtin(v.Kind, v.Name) {
			n++
		}
	}
	if n >= maxNames {
		return noRoom()
	}
	return nil
}

// roomFor refuses a new version that takes the account over its storage limit.
// Every version counts, also of removed names. Saving one again needs no room.
func (s *Service) roomFor(ctx context.Context, w catalogdomain.Writer, row *catalogdomain.Stored) error {
	if s.quota == nil || s.quota.StorageLimit(row.Owner) <= 0 {
		return nil
	}
	used, err := w.AccountBytes(ctx, row.Owner)
	if err != nil {
		return err
	}
	return s.quota.AllowDefinition(row.Owner, used, int64(len(row.Definition)))
}
