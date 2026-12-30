package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

// counted counts the reads of the store.
type counted struct {
	catalogdomain.Repo
	heads, templates, blocks int
}

func (c *counted) Head(ctx context.Context, o kernel.OwnerID, kind, name string) (catalogdomain.Head, error) {
	c.heads++
	return c.Repo.Head(ctx, o, kind, name)
}

func (c *counted) GetTemplate(ctx context.Context, o kernel.OwnerID, name string, v int) (*catalogdomain.Stored, error) {
	c.templates++
	return c.Repo.GetTemplate(ctx, o, name, v)
}

func (c *counted) GetBlock(ctx context.Context, o kernel.OwnerID, name string, v int) (*catalogdomain.Stored, error) {
	c.blocks++
	return c.Repo.GetBlock(ctx, o, name, v)
}

const manySlots = 30

// manyBlocks adds 30 blocks and a template with a slot for each, whose
// example is as long as text allows.
func manyBlocks(t *testing.T, s *catalog.Service, text string) {
	t.Helper()
	var slots, example []string
	for i := range manySlots {
		def := fmt.Sprintf(`{"name":"card-%d","fields":[{"name":"day","type":"text"}],"html":"{{day}}","sample":{}}`, i)
		if _, err := s.Make(ctx, "o_1", "agent", json.RawMessage(def)); err != nil {
			t.Fatal(err)
		}
		slots = append(slots, fmt.Sprintf(`{"name":"s%d","block":"card-%d","required":%v}`, i, i, i == 0))
		if i < 10 {
			example = append(example, fmt.Sprintf(`"s%d":{"day":%q}`, i, text))
		}
	}
	def := `{"name":"many","use_for":"x","guide":"x","slots":[` + strings.Join(slots, ",") + `],"example":{` + strings.Join(example, ",") + `}}`
	if _, err := s.Make(ctx, "o_1", "agent", json.RawMessage(def)); err != nil {
		t.Fatal(err)
	}
}

// The example is read a fixed number of times, however many blocks it has.
func TestOpeningATemplateReadsItsExampleOnce(t *testing.T) {
	repo := &counted{Repo: testRepo(t)}
	s := catalog.NewService(repo, upper{}, kernel.NewFakeClock(time.Now()))
	manyBlocks(t, s, strings.Repeat("x", 20_000))
	*repo = counted{Repo: repo.Repo}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, err := s.Get(ctx, "o_1", "many"); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if repo.blocks > manySlots {
		t.Errorf("read %d block versions for %d blocks", repo.blocks, manySlots)
	}
	if got := (after.TotalAlloc - before.TotalAlloc) >> 10; got > 25<<10 { // a parse for each block made 99 MB
		t.Errorf("made %d KB for a template of 200 KB", got)
	}
}

// A template that doesn't say which versions it was made with, as an import
// may bring, tries only so many.
func TestATemplateWithoutVersionsTriesOnlySoMany(t *testing.T) {
	repo := &counted{Repo: testRepo(t)}
	clock := kernel.NewFakeClock(time.Unix(100, 0))
	s := catalog.NewService(repo, upper{}, clock)
	var slots, example []string
	for i := range 10 {
		for v := range 20 {
			clock.Advance(time.Second)
			if _, err := s.Make(ctx, "o_1", "owner", block(fmt.Sprintf("card-%d", i), v)); err != nil {
				t.Fatal(err)
			}
		}
		slots = append(slots, fmt.Sprintf(`{"name":"s%d","block":"card-%d","required":true}`, i, i))
		example = append(example, fmt.Sprintf(`"s%d":{"day":"no version has this field"}`, i))
	}
	def := `{"name":"loose","use_for":"x","guide":"x","slots":[` + strings.Join(slots, ",") + `],"example":{` + strings.Join(example, ",") + `}}`
	err := repo.Change(ctx, "o_1", func(w catalogdomain.Writer) error {
		_, err := w.StartTemplate(ctx, &catalogdomain.Stored{Owner: "o_1", Name: "loose", Version: 1, Source: "agent", CreatedAt: clock.Now(), Definition: json.RawMessage(def)})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	*repo = counted{Repo: repo.Repo}
	if _, err := s.Get(ctx, "o_1", "loose"); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("a template whose example fits no version: %v", err)
	}
	if repo.blocks > 10+50 {
		t.Errorf("read %d block versions to open one template", repo.blocks)
	}
}

func block(name string, n int) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"name":%q,"fields":[],"html":"Card %d","sample":{}}`, name, n))
}

// Reading a template doesn't fill its blocks again: its example was checked
// when it was saved. The blocks here fill to 9 MB.
func TestReadingATemplateDoesNotFillItsBlocks(t *testing.T) {
	s := catalog.NewService(testRepo(t), upper{}, kernel.NewFakeClock(time.Now()))
	def := `{"name":"big","fields":[{"name":"rows","type":"list","fields":[{"name":"c","type":"text"}]}],"html":"{{#rows}}` +
		strings.Repeat("{{c}}", 190) + `{{/rows}}","sample":{"rows":[{"c":"a"}]}}`
	if _, err := s.Make(ctx, "o_1", "owner", json.RawMessage(def)); err != nil {
		t.Fatal(err)
	}
	var slots, example []string
	for i := range 20 {
		slots = append(slots, fmt.Sprintf(`{"name":"s%d","block":"big","required":%v}`, i, i == 0))
		example = append(example, fmt.Sprintf(`"s%d":{"rows":[%s]}`, i, strings.TrimSuffix(strings.Repeat(`{"c":"bbbbbbbbbbbbbbbbbbbbbbbbb"},`, 100), ",")))
	}
	def = `{"name":"wide","use_for":"x","guide":"x","slots":[` + strings.Join(slots, ",") + `],"example":{` + strings.Join(example, ",") + `}}`
	if _, err := s.Make(ctx, "o_1", "owner", json.RawMessage(def)); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	info, err := s.Get(ctx, "o_1", "wide")
	took := time.Since(started)
	runtime.ReadMemStats(&after)
	if err != nil || len(info.Example) < 60_000 || len(info.Blocks) != 0 {
		t.Fatalf("read %d bytes of example, %d kept blocks: %v", len(info.Example), len(info.Blocks), err)
	}
	made := (after.TotalAlloc - before.TotalAlloc) >> 10
	t.Logf("%d KB, %v", made, took)
	if made > 15<<10 {
		t.Errorf("made %d KB to read a template of 71 KB", made)
	}
}

// A change of block version keeps the look of every earlier template.
type changeReads struct{ *counted }
type changeWriter struct {
	catalogdomain.Writer
	n *int
}

func (r changeReads) Change(ctx context.Context, owner kernel.OwnerID, fn func(catalogdomain.Writer) error) error {
	return r.Repo.Change(ctx, owner, func(w catalogdomain.Writer) error { return fn(changeWriter{w, &r.blocks}) })
}
func (w changeWriter) GetBlock(ctx context.Context, o kernel.OwnerID, name string, v int) (*catalogdomain.Stored, error) {
	*w.n++
	return w.Writer.GetBlock(ctx, o, name, v)
}
func TestChoosingABlockSharesEarlierVersionsAcrossTemplates(t *testing.T) {
	r := changeReads{&counted{Repo: testRepo(t)}}
	clock := kernel.NewFakeClock(time.Unix(100, 0))
	old := catalog.NewService(forgetful{r}, upper{}, clock)
	steps := templateSteps{t: t, s: old, clock: clock}
	steps.run("day")
	for i := range 4 {
		raw := strings.Replace(dayReport, "day-report", fmt.Sprintf("report-%d", i), 1)
		if _, err := old.Make(ctx, "o_1", "owner", []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 19 {
		if _, err := old.Make(ctx, "o_1", "owner", block("day-card", i)); err != nil {
			t.Fatal(err)
		}
	}
	// Each version was once in use, as on a server before templates recorded them.
	s := catalog.NewService(r, upper{}, clock)
	r.blocks = 0
	if err := s.Change(ctx, "o_1", "block", "day-card", "use", 1); err != nil {
		t.Fatal(err)
	}
	if r.blocks > 51 {
		t.Errorf("read %d versions in one change", r.blocks)
	}
	for i := range 4 {
		row, err := r.GetTemplate(ctx, "o_1", fmt.Sprintf("report-%d", i), 1)
		if err != nil || row.Blocks["day-card"] != 1 {
			t.Fatalf("report %d: %v, %v", i, row, err)
		}
	}
}
