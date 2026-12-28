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

func TestTheListAsksOnceForWhatItShows(t *testing.T) {
	repo := &counted{Repo: testRepo(t)}
	s := catalog.NewService(repo, upper{}, kernel.NewFakeClock(time.Now()))
	manyBlocks(t, s, "Monday")
	*repo = counted{Repo: repo.Repo}
	first, err := s.List(ctx, "o_1")
	if err != nil {
		t.Fatal(err)
	}
	if repo.heads > 0 || repo.templates+repo.blocks > manySlots+1 {
		t.Errorf("the first list: %d single heads, %d templates, %d blocks read", repo.heads, repo.templates, repo.blocks)
	}
	*repo = counted{Repo: repo.Repo}
	again, err := s.List(ctx, "o_1")
	if err != nil || fmt.Sprint(again) != fmt.Sprint(first) {
		t.Errorf("the second list differs: %v", err)
	}
	if repo.heads+repo.templates+repo.blocks > 0 {
		t.Errorf("the second list read %d heads, %d templates, %d blocks again", repo.heads, repo.templates, repo.blocks)
	}
	if _, err := s.Browse(ctx, "o_1", catalog.Query{}); err != nil || repo.heads > 0 {
		t.Errorf("Templates asked for %d single heads, %v", repo.heads, err)
	}
	// What changes shows at once.
	if err := s.Change(ctx, "o_1", "block", "card-3", "delete", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Make(ctx, "o_1", "owner", json.RawMessage(`{"name":"card-4","use_for":"Better","fields":[],"html":"x","sample":{}}`)); err != nil {
		t.Fatal(err)
	}
	now, _ := s.List(ctx, "o_1")
	if len(now.Templates) != len(first.Templates)-1 || !strings.Contains(fmt.Sprint(now), "Better") {
		t.Errorf("a removed and a changed block are not in the list: %v", now)
	}
	all, _ := s.Browse(ctx, "o_1", catalog.Query{Kind: "template", Q: "many"})
	if len(all.Items) != 1 || all.Items[0].Missing != "card-3" {
		t.Errorf("the template doesn't name its removed block: %+v", all.Items)
	}
}
