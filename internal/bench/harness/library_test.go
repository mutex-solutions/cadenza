package harness

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
)

// Search already knows about an artifact created in this transaction. It
// needn't read it back or ask Postgres to lock the row we just inserted.
func TestPublishingNewArtifactsNeedsNoSearchLookup(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			ctx := t.Context()
			s, err := open(ctx, smallOptions(t), eng, "publish")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			want := 14
			if eng.Name == "postgres" {
				want = 16
			}
			// A note that starts private has its rule to store as well.
			readProbe{t: t, h: s.env.Handler}.newNotesFollowLevel(s.w.owner)
			for _, name := range []string{"owner-draft-publish", "owner-upload"} {
				a, ok := byName(name)
				if !ok {
					t.Fatalf("missing action %s", name)
				}
				if err := a.Setup(ctx, s.w, 5); err != nil {
					t.Fatal(err)
				}
				for i := range 5 {
					call := new(sqlcount.Call)
					s.env.Counter.StartTrace()
					if err := serveDirect(sqlcount.WithCall(ctx, call), s.env.Handler, a.Call(s.w, i)); err != nil {
						t.Fatal(err)
					}
					// Count the mandatory version history write separately from the
					// original publish budget, and check search itself even on a cheaper path.
					history := 0
					for _, q := range s.env.Counter.EndTrace() {
						if strings.Contains(q.SQL, "name: AddTrace ") {
							history += q.Count
						}
						if isSearchLookup(q.SQL) {
							t.Errorf("%s: needless search lookup: %s", name, q.SQL)
						}
					}
					if history != 1 || int(call.Statements())-history > want {
						t.Errorf("%s: %d statements including %d history writes, want at most %d plus one history write", name, call.Statements(), history, want)
					}
				}
			}
		})
	}
}

func isSearchLookup(query string) bool {
	return strings.HasPrefix(query, "SELECT 1 FROM search_read ") ||
		strings.HasPrefix(query, "SELECT 1 FROM threads WHERE owner_id =") && strings.HasSuffix(query, " FOR UPDATE")
}

// The library is what the owner looks at most. Its statements are counted
// here, sign-in included, so that a page that needs one more says so: the
// rows, their facts with the access level, the received copies, the
// counts and the agents that have work here; a page with pictures also reads
// which of their files the owner has; a search also reads the names of machines, agents and repos, and
// where in the page's artifacts the words are.
func TestALibraryPageReadsOnlyWhatItShows(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			ctx := t.Context()
			s, err := open(ctx, smallOptions(t), eng, "library")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			if err := libraryCursors(ctx, s.w, 0); err != nil {
				t.Fatal(err)
			}
			for _, c := range []struct {
				path string
				want int64
			}{
				{"?", 8},
				{"?cursor=" + s.w.queue[0], 6},
				{"?who=agents&also=approved", 7},
				{"?agent=codex&also=only_you", 6},
				{"?q=checkout", 10},
				{"?q=fix+login", 9},
			} {
				took := int64(math.MaxInt64)
				for range 10 { // the least: the server's own work only adds to some
					before := s.env.Counter.Statements()
					if err := serveDirect(ctx, s.env.Handler, Call{Method: "GET", Path: "/api/v1/library" + c.path, Token: s.w.owner}); err != nil {
						t.Fatal(err)
					}
					took = min(took, s.env.Counter.Statements()-before)
				}
				if took != c.want {
					t.Errorf("library%s: %d statements, want %d", c.path, took, c.want)
				}
			}
		})
	}
}
