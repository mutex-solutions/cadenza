package catalog_test

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/template"
)

// Render already validates stored data. Collecting the files and question
// for a post should not pay for decoding and checking that data again.
func TestPostUsesOneTemplatePass(t *testing.T) {
	s := newService(t)
	for _, name := range []string{"progress", "options", template.LayoutName} {
		t.Run(name, func(t *testing.T) {
			d, _ := template.Builtin(name)
			data := d.Example
			if name == template.LayoutName {
				data = json.RawMessage(`{"$pages":[{"id":"a","title":"A","blocks":[{"block":"text","value":"hello"}]}]}`)
			}
			once := testing.AllocsPerRun(100, func() {
				if name == template.LayoutName {
					l, err := template.ParseLayout(data)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := l.Render(upper{}); err != nil {
						t.Fatal(err)
					}
					return
				}
				d, _ := template.Builtin(name)
				if _, err := d.Render(data, upper{}); err != nil {
					t.Fatal(err)
				}
			})
			// The least of up to twenty: with the race detector on, a sync.Pool
			// drops what it holds at random, and then the encoder is made again.
			got := once + 100
			for range 20 {
				if got <= once+5 {
					break
				}
				got = min(got, testing.AllocsPerRun(100, func() {
					if _, err := s.Check(ctx, "o_1", name, 0, data); err != nil {
						t.Fatal(err)
					}
				}))
			}
			// Allow the question object and small differences in encoder reuse.
			if got > once+5 {
				t.Errorf("%s: %.0f allocations, one render takes %.0f", name, got, once)
			}
		})
	}
}
