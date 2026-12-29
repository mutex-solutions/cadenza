package catalog_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

func TestBrowseSearchLength(t *testing.T) {
	s := newService(t)
	q := catalog.Query{Q: strings.Repeat("界", 200)}
	if _, err := s.Browse(ctx, "owner", q); err != nil {
		t.Fatal(err)
	}
	q.Q += "a"
	if _, err := s.Browse(ctx, "owner", q); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("201 characters: %v", err)
	}
}

func TestBrowsePreparesSearchOnce(t *testing.T) {
	s := newService(t)
	// Neither search matches. Extra words should cost one split, not one per card.
	allocs := func(text string) float64 {
		return testing.AllocsPerRun(5, func() {
			list, err := s.Browse(ctx, "owner", catalog.Query{Q: text})
			if err != nil || len(list.Items) != 0 {
				t.Fatalf("got %d matches, %v", len(list.Items), err)
			}
		})
	}
	short := allocs("zzzzzzz")
	long := allocs("zzzzzzz " + strings.Repeat("abc ", 40))
	if long-short > 32 {
		t.Fatalf("extra search allocations: %.0f", long-short)
	}
}
