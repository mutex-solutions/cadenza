package harness

import (
	"math"
	"os"
	"testing"
)

// The library is what the owner looks at most. Its statements are counted
// here, sign-in included, so that a page that needs one more says so: the
// rows, their facts with the access level, the received copies and the
// counts; a search also reads the names of machines, agents and repos, and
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
				{"?", 7},
				{"?cursor=" + s.w.queue[0], 6},
				{"?who=agents&also=approved", 7},
				{"?q=checkout", 9},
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
