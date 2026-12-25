package storetest

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testLibrarySessionCounts compares the counts of each session with the Go
// model: agents' unstarred artifacts, archived ones only when asked for,
// whatever else the filter keeps.
func testLibrarySessionCounts(t *testing.T, s Store) {
	fx := buildLibraryFixture(t, s)
	read := map[string]bool{}
	for i, r := range fx.threads {
		if i%2 == 0 {
			continue
		}
		th, err := s.Library().GetThread(ctx, owner, r.id)
		must(t, err)
		th.MarkRead(th.UpdatedAt)
		must(t, s.Library().UpdateThread(ctx, th))
		read[r.id] = true
	}
	// A session nobody posted in has no counts; the order asked for is kept.
	ids := []string{fx.sessions[2], "s_none", fx.sessions[0], fx.sessions[1]}
	for _, archived := range []bool{false, true} {
		for _, now := range []int64{fx.now, fx.later} {
			f := library.Filter{Archived: archived, Now: now, NeedsYou: true, Words: []string{"checkout"}}
			want := modelSessionCounts(fx, read, ids, f)
			got, err := s.Library().LibrarySessionCounts(ctx, owner, ids, f)
			must(t, err)
			if !slices.Equal(got, want) || len(want) != len(fx.sessions) {
				t.Fatalf("archived %v at %d: sessions %+v, want %+v", archived, now, got, want)
			}
		}
	}
	other, err := s.Library().LibrarySessionCounts(ctx, "o_someone_else", ids, library.Filter{Now: fx.now})
	must(t, err)
	if len(other) != 0 {
		t.Fatalf("another owner counts %+v", other)
	}
}

// modelSessionCounts is what the store must answer; read names the artifacts opened since.
func modelSessionCounts(fx *libraryFixture, read map[string]bool, ids []string, f library.Filter) []library.SessionCount {
	var out []library.SessionCount
	for _, id := range ids {
		c := library.SessionCount{ID: id}
		for _, r := range fx.threads {
			if r.sessionID != id || r.starred || r.author != permissiondomain.AuthorAgent || (!f.Archived && r.status == librarydomain.ThreadArchived) {
				continue
			}
			c.Total++
			c.Unread += b2i(!read[r.id])
			c.NeedsYou += b2i(r.needsYou(f.Now))
		}
		if c.Total > 0 {
			out = append(out, c)
		}
	}
	return out
}
