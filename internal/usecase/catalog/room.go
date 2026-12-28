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
		return catalogdomain.Head{}, kernel.Invalid("keep at most %d names of each kind", maxNames).WithFix("remove one in Templates first")
	}
	if h.Use == 0 && ever >= maxNamesEver {
		return catalogdomain.Head{}, kernel.Invalid("an account can have %d names of each kind, with the ones removed", maxNamesEver).WithFix("add a version to a name you have")
	}
	return h, nil
}
