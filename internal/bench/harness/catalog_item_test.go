package harness

import (
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The page of a template names the artifacts that use it. It once looked for
// them in the text of everything ever posted, 250 ms for 10,000 artifacts, and
// listed them all.
func TestATemplatesPageDoesNotReadWhatWasPosted(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			s, err := open(t.Context(), smallOptions(t), eng, "catalog-item")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			// More artifacts of the template than the page names.
			if err := s.w.giveEveryAgentThreads(t.Context(), 60); err != nil {
				t.Fatal(err)
			}
			a, _ := byName("catalog-item")
			var out struct {
				UsedIn []spec.CatalogThread `json:"used_in"`
				More   bool                 `json:"used_in_more"`
			}
			s.env.Counter.StartTrace()
			_, err = s.w.c.Do(t.Context(), a.Call(s.w, 0), &out)
			trace := s.env.Counter.EndTrace()
			if err != nil {
				t.Fatal(err)
			}
			if len(out.UsedIn) != 100 || !out.More {
				t.Errorf("the page lists %d artifacts, more: %v; want the newest 100 and that there are more", len(out.UsedIn), out.More)
			}
			for _, st := range trace {
				if strings.Contains(st.SQL, "attachments") {
					t.Errorf("opening a template reads the posted content: %s", st.SQL)
				}
			}
		})
	}
}
