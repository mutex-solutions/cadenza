package library

import (
	"context"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
)

// Library is one page of the owner's library. The first page
// also counts the whole library, so "5 of 1,240" and every group heading are
// true before the rest is loaded; later pages are one read each.
func (s *Service) Library(ctx context.Context, owner kernel.OwnerID, in Query) (Page, error) {
	f, err := ParseFilter(in)
	if err != nil {
		return Page{}, err
	}
	f.Now = kernel.Millis(s.clock.Now())
	after, err := ParseCursor(in.Cursor)
	if err != nil {
		return Page{}, err
	}
	limit, err := PageLimit(in.Limit)
	if err != nil {
		return Page{}, err
	}
	reading, err := s.prepareSearch(ctx, owner, &f)
	if err != nil {
		return Page{}, err
	}
	// Taken before reading: whatever commits later is in the events after
	// it, so a client following them misses nothing (it may see a change
	// twice, which it applies once).
	out := Page{AsOf: s.pub.Released(), Items: make([]Item, 0, limit)}
	var counts func() ([]CountRow, error)
	pageRead := func() {}
	if after == nil {
		// The counts are read beside the rows, as two statements and not one
		// snapshot (see Pages): neither needs the other, but for the number of
		// received copies, which the page hands over.
		read := make(chan struct{})
		pageRead = sync.OnceFunc(func() { close(read) })
		f.Received = &ReceivedCount{PageRead: read}
		var stop func()
		counts, stop = beside(ctx, func(ctx context.Context) ([]CountRow, error) { return s.store.LibraryCounts(ctx, owner, f) })
		defer stop()
		out.StillReading = reading
	}
	rows, err := s.store.LibraryPage(ctx, owner, PageQuery{Filter: f, After: after, Limit: limit + 1})
	pageRead()
	if err != nil {
		return Page{}, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		out.Next = Cursor{UpdatedAt: kernel.Millis(last.UpdatedAt), ID: last.ID}.String()
	}
	if out.Items, err = s.foundItems(ctx, f.Words, rows, out.Items); err != nil {
		return Page{}, err
	}
	if ids := sessionIDs(rows); in.Sessions && len(ids) > 0 {
		if out.Sessions, err = s.store.LibrarySessionCounts(ctx, owner, ids, f); err != nil {
			return Page{}, err
		}
	}
	if counts != nil {
		rows, err := counts()
		if err != nil {
			return Page{}, err
		}
		c := FoldCounts(rows)
		out.Counts = &c
	}
	return out, nil
}

// beside runs read while the caller goes on. The caller gets its result from
// wait, and a panic of it too, so that one request fails and not the server.
// stop ends it early and returns when it has ended.
func beside[T any](ctx context.Context, read func(context.Context) (T, error)) (wait func() (T, error), stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	var out T
	var err error
	var panicked any
	go func() {
		defer close(done)
		defer func() { panicked = recover() }()
		out, err = read(ctx)
	}()
	wait = func() (T, error) {
		<-done
		if panicked != nil {
			panic(panicked)
		}
		return out, err
	}
	return wait, func() { cancel(); <-done }
}

// prepareSearch gives the filter the machines, agents and repos each word
// names (names are matched in Go, see Places), and tells whether the search may
// miss text that is not read yet. It asks before the rows are read: a fill that
// ends in between would otherwise hide that they miss some.
func (s *Service) prepareSearch(ctx context.Context, owner kernel.OwnerID, f *Filter) (reading bool, err error) {
	if len(f.Words) == 0 {
		return false, nil
	}
	places, err := s.store.LibraryPlaces(ctx, owner)
	if err != nil {
		return false, err
	}
	f.Places = places.Match(f.Words, searchtext.Name, accessdomain.AgentLabel)
	if f.Originals {
		agents, err := s.store.SharedAgents(ctx, owner)
		if err != nil {
			return false, err
		}
		f.SharedPlaces = librarydomain.Places{Agents: agents}.Match(f.Words, searchtext.Name, accessdomain.AgentLabel)
	}
	return s.store.SearchBehind(ctx, owner)
}

// sessionIDs are the agent sessions with a row on the page, each once.
func sessionIDs(rows []PageRow) []string {
	var ids []string
	seen := map[string]bool{}
	for _, r := range rows {
		if r.SessionID == "" || seen[r.SessionID] {
			continue
		}
		seen[r.SessionID] = true
		ids = append(ids, r.SessionID)
	}
	return ids
}

// items turns a page's rows into its items, with what each row says.
func (s *Service) items(ctx context.Context, rows []PageRow, out []Item) ([]Item, error) {
	facts, err := s.rowFacts(ctx, rows)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		item := r.Item()
		if r.SharedSlug != "" {
			item.SharedURL = s.sharedURL(ctx, r.SharedSlug)
		}
		f := facts[r.ID]
		item.RowExtras = rowExtras(r, f)
		if ref, ok := thumbable(r, f); ok && s.files != nil {
			// A missing or unreachable file only costs the thumbnail.
			if u, err := s.files.RowURL(ctx, ref); err == nil {
				item.ThumbURL = u.URL
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// foundItems is items, with where inside each artifact the words of a search
// are. That is read beside what the rows say: neither needs the other.
func (s *Service) foundItems(ctx context.Context, words []string, rows []PageRow, out []Item) ([]Item, error) {
	if len(words) == 0 {
		return s.items(ctx, rows, out)
	}
	found, stop := beside(ctx, func(ctx context.Context) (map[string][]FoundPart, error) { return s.foundIn(ctx, words, rows) })
	defer stop()
	items, err := s.items(ctx, rows, out)
	if err != nil {
		return nil, err
	}
	places, err := found()
	if err != nil {
		return nil, err
	}
	for i := range items {
		if parts := places[items[i].ID]; len(parts) > 0 {
			items[i].Found = PickFound(items[i].Title, words, parts)
		}
	}
	return items, nil
}

// foundIn reads where inside the page's artifacts the words of a search are,
// in one go for each owner. A copy shared with you is found by its title only.
func (s *Service) foundIn(ctx context.Context, words []string, rows []PageRow) (map[string][]FoundPart, error) {
	return perOwner(rows, func(r PageRow) bool {
		return r.original() || r.SharedSlug == "" && r.Author != permissiondomain.AuthorShared
	},
		func(owner kernel.OwnerID, ids []string) (map[string][]FoundPart, error) {
			return s.store.LibraryFound(ctx, owner, ids, words)
		})
}

// rowFacts reads the page's row facts in one go for each owner; shared copies
// have none, and somebody else's artifact only what an invited person may know.
func (s *Service) rowFacts(ctx context.Context, rows []PageRow) (map[string]RowFacts, error) {
	facts, err := perOwner(rows, func(r PageRow) bool { return r.SharedSlug == "" },
		func(owner kernel.OwnerID, ids []string) (map[string]RowFacts, error) {
			return s.store.LibraryRowFacts(ctx, owner, ids, s.clock.Now())
		})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.original() {
			facts[r.ID] = memberFacts(facts[r.ID])
		}
	}
	return facts, nil
}

// Star stars an artifact. Stars are the owner's own marks: starring
// leaves the artifact as it was, so it does not move in the library.
func (s *Service) Star(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.setStar(ctx, owner, id, true)
}

// Unstar removes the owner's star from an artifact.
func (s *Service) Unstar(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.setStar(ctx, owner, id, false)
}

func (s *Service) setStar(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThread(ctx, owner, id)
		if err != nil {
			return err
		}
		var changed bool
		if on {
			changed, err = r.AddStar(ctx, owner, t.ID, now)
		} else {
			changed, err = r.RemoveStar(ctx, owner, t.ID)
		}
		if err != nil || !changed {
			return err
		}
		// Other devices of the owner update their star from this event.
		_, err = rec.add(ctx, eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventStarChanged, ThreadID: t.ID, RefID: t.ID, At: now})
		return err
	})
}
