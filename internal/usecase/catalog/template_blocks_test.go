package catalog_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

const dayReport = `{"name":"day-report","use_for":"Reports","guide":"Name the day","slots":[{"block":"day-card","name":"card","required":true}],"example":{"card":{"day":"Friday"}}}`

// templateSteps adds a block and a template that uses it, one step a second.
type templateSteps struct {
	t     *testing.T
	s     *catalog.Service
	clock *kernel.FakeClock
	n     int
}

func (w *templateSteps) run(steps string) {
	w.t.Helper()
	for step := range strings.FieldsSeq(steps) {
		w.clock.Advance(time.Second)
		w.n++
		if err := w.step(step); err != nil {
			w.t.Fatalf("%s: %v", step, err)
		}
	}
}

func (w *templateSteps) step(step string) error {
	if version, use := strings.CutPrefix(step, "use"); use {
		return w.s.Change(ctx, "o_1", "block", "day-card", "use", int(version[0]-'0'))
	}
	source, text := "agent", dayReport
	switch step {
	case "save":
		source, step = "owner", "report"
	case "delete":
		return w.s.Change(ctx, "o_1", "block", "day-card", "delete", 0)
	case "paste":
		source, step = "owner", "day"
	}
	if step != "report" {
		text = fmt.Sprintf(`{"name":"day-card","fields":[{"type":"text","name":%q,"required":true}],"html":"Look %d {{%s}}","sample":{%q:"Monday"}}`, step, w.n, step, step)
	}
	_, err := w.s.Make(ctx, "o_1", source, []byte(text))
	return err
}

// filled is the block version a new page of the template gets.
func (w *templateSteps) filled() int {
	w.t.Helper()
	out, err := w.s.Check(ctx, "o_1", "day-report", 0, []byte(`{"card":{"day":"Tuesday"}}`))
	if err != nil {
		w.t.Fatal(err)
	}
	return out.Files[0].Block.Version
}

func TestWhichBlockVersionATemplateKeeps(t *testing.T) {
	for _, c := range []struct {
		name  string
		steps string // make block fields, use N, paste, delete, or the report and save it again
		want  int
	}{
		{"a later version", "day report day use2", 1},
		{"the version in use when it was made", "day day use2 report day use3", 2},
		{"a proposal that waited and was chosen later", "day day report use2", 1},
		{"a proposal that waited, chosen after another", "day day report day use3 use2", 1},
		{"the block in use when the owner saves it again", "day day report use2 save", 2},
		{"one that waited but doesn't fit", "day date report use2", 1},
		{"one that fits before a newer that doesn't", "day report date use2 day use3", 1},
		{"never a proposal nobody chose", "day day day use3 report date use4", 3},
		{"the earlier version somebody went back to", "day day use2 report use1", 2},
		{"there and back", "day day use2 report use1 use2 use1", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			clock := kernel.NewFakeClock(time.Unix(100, 0))
			w := &templateSteps{t: t, clock: clock, s: catalog.NewService(testRepo(t), upper{}, clock)}
			w.run(c.steps)
			if got := w.filled(); got != c.want {
				t.Errorf("filled version %d, want %d", got, c.want)
			}
		})
	}
}

// Templates of v0.3.14 and v0.3.15 don't say which versions they were made
// with. They stay as they look, also when another version is chosen now.
func TestTemplateFromBeforeKeepsItsLook(t *testing.T) {
	for _, c := range []struct {
		name          string
		before, after string
		looks, stays  int
	}{
		{"made while a proposal waited", "day day report", "use2", 1, 1},
		{"already changed to the proposal", "day day report use2", "use1", 2, 2},
		{"already back at the earlier version", "day day use2 report use1", "use2", 1, 1},
		{"a paste after it", "day day report", "paste", 1, 1},
		{"deleted, added again and chosen", "day day report", "use2 delete day use3", 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := testRepo(t)
			w := &templateSteps{t: t, clock: kernel.NewFakeClock(time.Unix(100, 0))}
			w.s = catalog.NewService(forgetful{repo}, upper{}, w.clock)
			w.run(c.before)
			w.s = catalog.NewService(repo, upper{}, w.clock)
			if got := w.filled(); got != c.looks {
				t.Fatalf("before: filled version %d, want %d", got, c.looks)
			}
			w.run(c.after)
			if got := w.filled(); got != c.stays {
				t.Errorf("after: filled version %d, want %d", got, c.stays)
			}
		})
	}
}

// forgetful saves as those releases did: without the versions of the blocks.
type forgetful struct{ catalogdomain.Repo }

type forgetfulWriter struct{ catalogdomain.Writer }

func (f forgetful) Change(ctx context.Context, owner kernel.OwnerID, fn func(catalogdomain.Writer) error) error {
	return f.Repo.Change(ctx, owner, func(w catalogdomain.Writer) error { return fn(forgetfulWriter{w}) })
}

func (f forgetfulWriter) StartTemplate(ctx context.Context, row *catalogdomain.Stored) (bool, error) {
	row.Blocks = nil
	return f.Writer.StartTemplate(ctx, row)
}

func (forgetfulWriter) TemplatesWithout(context.Context, kernel.OwnerID, string) ([]catalogdomain.Stored, error) {
	return nil, nil
}
