package catalog_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

func TestBlockAddressContext(t *testing.T) {
	s := newService(t)
	check := s.CheckPaste(ctx, "o_1", `{"name":"my-card","fields":[],"html":"<p>a//b.c</p><img src='//intranet/x.png'><img src='//[::1]/x.png'>","script":"//utils.js: helpers","sample":{}}`, "", nil)
	if len(check.Problems) > 0 || strings.Join(check.Warnings, ",") != "Would not load: //intranet/x.png,Would not load: //[::1]/x.png" {
		t.Fatalf("addresses: %v %v", check.Warnings, check.Problems)
	}
}

func TestBlockFileNeedsChosenVersion(t *testing.T) {
	repo := testRepo(t)
	s := catalog.NewService(repo, upper{}, kernel.NewFakeClock(time.Now()))
	add := func(i int) {
		t.Helper()
		if _, err := s.Make(ctx, "o_1", "agent", []byte(fmt.Sprintf(`{"name":"my-card","fields":[],"html":"Card %d","sample":{}}`, i))); err != nil {
			t.Fatal(err)
		}
	}
	change := func(action string, i int) {
		t.Helper()
		if err := s.Change(ctx, "o_1", "block", "my-card", action, i); err != nil {
			t.Fatal(err)
		}
	}
	check := func(i int, want bool) {
		t.Helper()
		_, err := s.CheckBlockFile(ctx, repo, "o_1", media.BlockUse{Name: "my-card", Version: i, Data: []byte(`{}`)})
		if (err == nil) != want {
			t.Errorf("version %d: want usable %v, got %v", i, want, err)
		}
	}
	add(1)
	add(2)
	add(3)
	check(2, false)
	check(3, false)
	change("discard", 0)
	check(3, false)
	add(4)
	change("use", 4)
	check(4, true)
	change("use", 1)
	check(4, true)
	check(2, false)
}
