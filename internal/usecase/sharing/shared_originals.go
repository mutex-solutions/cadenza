package sharing

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SharedOriginal is somebody else's artifact a person may open or is invited
// to.
type SharedOriginal struct {
	Owner       kernel.OwnerID
	ArtifactID  string
	Role        string // librarydomain.RoleEdit or RoleView
	State       string // librarydomain.ShareIn or ShareInvited
	Title, Kind string
	ReceivedAt  time.Time
	UpdatedAt   time.Time
	LinkID      string // SharePerson.LinkID
}

// listOriginals is the store's list as it stands with the links an admin took
// down: an invitation that came by one is over, and one by handle as well keeps
// its own role.
func (s *Service) listOriginals(ctx context.Context, person, from kernel.OwnerID) ([]SharedOriginal, error) {
	now := s.d.Clock.Now()
	rows, err := s.d.Store.ListSharedOriginals(ctx, person, from, now, maxShared)
	if err != nil {
		return nil, err
	}
	out := rows[:0]
	for _, o := range rows {
		if o.State == librarydomain.ShareInvited && s.linkIsDown(o.LinkID) {
			p, err := s.personOn(ctx, s.d.Store, o.ArtifactID, person, now)
			if err != nil {
				return nil, err
			}
			if !p.open(now) {
				continue
			}
			o.Role = p.Role
		}
		out = append(out, o)
	}
	return out, nil
}

// SharedWhat is Shared with you with the kinds of rows what names, separated
// by commas (sharingdomain.Item*), as one list. A kind this server doesn't
// know is passed over: a newer app may ask for more.
func (s *Service) SharedWhat(ctx context.Context, person kernel.OwnerID, from, what string) (SharedList, error) {
	kinds := strings.Split(what, ",")
	for i := range kinds {
		kinds[i] = strings.TrimSpace(kinds[i])
	}
	copies, pages := slices.Contains(kinds, sharingdomain.ItemCopy), slices.Contains(kinds, sharingdomain.ItemPage)
	v, err := s.viewer(ctx, person)
	if err != nil {
		return SharedList{}, err
	}
	out := SharedList{Items: []SharedItem{}}
	if copies || pages {
		list := s.listBoth
		switch {
		case !pages:
			list = s.d.Store.ListShared
		case !copies:
			list = s.d.Store.ListSharedPages
		}
		if out, err = s.receivedItems(ctx, person, from, list, v); err != nil {
			return SharedList{}, err
		}
	}
	if !slices.Contains(kinds, sharingdomain.ItemOriginal) {
		return out, nil
	}
	originals, err := s.sharedOriginals(ctx, person, kernel.OwnerID(from), v)
	if err != nil {
		return SharedList{}, err
	}
	// Both have the newest maxShared of theirs, so the newest of the two
	// together are among them.
	out.Items = append(out.Items, originals...)
	slices.SortFunc(out.Items, func(a, b SharedItem) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	out.Items = out.Items[:min(len(out.Items), maxShared)]
	return out, nil
}

// sharedOriginals are the artifacts somebody opened to person. An invitation
// shows who, what kind and which role: not the title, nor when the artifact
// last changed. One whose sender has no handle waits, as a request does.
func (s *Service) sharedOriginals(ctx context.Context, person, from kernel.OwnerID, v *viewer) ([]SharedItem, error) {
	rows, err := s.listOriginals(ctx, person, from)
	if err != nil {
		return nil, err
	}
	ids := make([]kernel.OwnerID, len(rows))
	for i := range rows {
		ids[i] = rows[i].Owner
	}
	if err := v.load(ctx, s.d.Store, ids); err != nil {
		return nil, err
	}
	people := map[kernel.OwnerID]Person{}
	out := make([]SharedItem, 0, len(rows))
	for _, o := range rows {
		who, known := people[o.Owner]
		if !known {
			who = v.person(v.profiles[o.Owner])
			people[o.Owner] = who
		}
		if o.State != librarydomain.ShareIn && who.Handle == "" && s.publicMode() {
			continue
		}
		out = append(out, originalAs(o, who))
	}
	return out, nil
}

func originalAs(o SharedOriginal, from Person) SharedItem {
	received := kernel.Millis(o.ReceivedAt)
	it := SharedItem{What: sharingdomain.ItemOriginal, ID: o.ArtifactID, From: from, State: sharingdomain.ShareRequest, Kind: o.Kind, Role: o.Role,
		CreatedAt: received, UpdatedAt: received}
	if o.State == librarydomain.ShareIn {
		it.State, it.Title, it.UpdatedAt = sharingdomain.ShareAccepted, o.Title, kernel.Millis(o.UpdatedAt)
	}
	return it
}
