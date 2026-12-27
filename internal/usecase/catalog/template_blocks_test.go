package catalog_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

func TestWhichBlockVersionATemplateKeeps(t *testing.T) {
	const report = `{"name":"day-report","use_for":"Reports","guide":"Name the day","slots":[{"block":"day-card","name":"card","required":true}],"example":{"card":{"day":"Friday"}}}`
	card := func(field, html string) string {
		return fmt.Sprintf(`{"name":"day-card","fields":[{"type":"text","name":%q,"required":true}],"html":"%s{{%s}}","sample":{%q:"Monday"}}`, field, html, field, field)
	}
	for _, c := range []struct {
		name  string
		steps string // make block fields, use N, or the report
		want  int
	}{
		{"a later version", "day report day use2", 1},
		{"the version in use when it was made", "day day use2 report day use3", 2},
		{"a proposal that waited and was chosen later", "day day report use2", 2},
		{"one that waited but doesn't fit", "day date report use2", 1},
		{"one that fits before a newer that doesn't", "day report date use2 day use3", 1},
		{"never a proposal nobody chose", "day day day use3 report date use4", 3},
		{"the earlier version somebody went back to", "day day use2 report use1", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			clock := kernel.NewFakeClock(time.Unix(100, 0))
			s := catalog.NewService(testRepo(t), upper{}, clock)
			for i, step := range strings.Fields(c.steps) {
				clock.Advance(time.Second)
				var err error
				if version, use := strings.CutPrefix(step, "use"); use {
					err = s.Change(ctx, "o_1", "block", "day-card", "use", int(version[0]-'0'))
				} else {
					text := report
					if step != "report" {
						text = card(step, fmt.Sprint("Look ", i, " "))
					}
					_, err = s.Make(ctx, "o_1", "agent", []byte(text))
				}
				if err != nil {
					t.Fatalf("%s: %v", step, err)
				}
			}
			out, err := s.Check(ctx, "o_1", "day-report", 0, []byte(`{"card":{"day":"Tuesday"}}`))
			if err != nil {
				t.Fatal(err)
			}
			if got := out.Files[0].Block.Version; got != c.want {
				t.Errorf("filled version %d, want %d", got, c.want)
			}
		})
	}
}
