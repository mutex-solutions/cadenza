package catalog_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

const (
	manyVersions = 20
	textBytes    = 20_000
)

// manyTemplateVersions adds a template with 19 versions of the owner, the last
// in use, and one of an agent that waits. Each has two long texts.
func manyTemplateVersions(t *testing.T) (*catalog.Service, *counted) {
	t.Helper()
	repo := &counted{Repo: testRepo(t)}
	clock := kernel.NewFakeClock(time.Unix(100, 0))
	s := catalog.NewService(repo, upper{}, clock)
	long := strings.Repeat("x", textBytes)
	for n := 1; n <= manyVersions; n++ {
		source := "owner"
		if n == manyVersions {
			source = "agent"
		}
		clock.Advance(time.Second)
		def := fmt.Sprintf(`{"name":"plan-b","use_for":"x","guide":"guide %d","slots":[{"name":"a","block":"text","required":true},{"name":"b","block":"text"}],"example":{"a":%q,"b":%q}}`, n, long, long)
		if _, err := s.Make(ctx, "o_1", source, json.RawMessage(def)); err != nil {
			t.Fatal(err)
		}
	}
	*repo = counted{Repo: repo.Repo}
	return s, repo
}

// A template's page shows the version in use and the one that waits. The
// others are only listed.
func TestATemplatesPageReadsOnlyTheVersionsItShows(t *testing.T) {
	s, repo := manyTemplateVersions(t)
	item, err := s.Item(ctx, "o_1", "template", "plan-b")
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Versions) != manyVersions || item.Entry.Version != manyVersions-1 || item.Entry.WaitingVersion != manyVersions {
		t.Fatalf("%d versions, %d in use, %d waits", len(item.Versions), item.Entry.Version, item.Entry.WaitingVersion)
	}
	for _, v := range item.Versions {
		if shown := v.Version >= manyVersions-1; shown != (v.Definition != nil) || v.Source == "" || v.CreatedAt == "" {
			t.Errorf("version %d: a definition of %d bytes, source %q, added %q", v.Version, len(v.Definition), v.Source, v.CreatedAt)
		}
	}
	if !strings.Contains(string(item.Definition), `"guide 19"`) {
		t.Errorf("the definition in use is %.80s", item.Definition)
	}
	if raw, _ := json.Marshal(item); len(raw) > 10*textBytes {
		t.Errorf("the page of a template with %d versions is %d bytes", manyVersions, len(raw))
	}
	if repo.templates > 4 {
		t.Errorf("read %d versions", repo.templates)
	}
}

// An earlier version is read when somebody opens it, and only that one.
func TestAnEarlierVersionOfATemplateIsReadWhenItIsOpened(t *testing.T) {
	s, _ := manyTemplateVersions(t)
	item, err := s.ItemWithVersion(ctx, "o_1", "template", "plan-b", 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range item.Versions {
		if v.Version == 3 && !strings.Contains(string(v.Definition), `"guide 3"`) {
			t.Errorf("version 3 opened: %.80s", v.Definition)
		}
		if v.Version == 4 && v.Definition != nil {
			t.Error("version 4 came with version 3")
		}
	}
	if _, err := s.ItemWithVersion(ctx, "o_1", "template", "plan-b", 99); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("a version there never was: %v", err)
	}
}
