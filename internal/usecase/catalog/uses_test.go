package catalog_test

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
)

type recentUses struct{ catalogdomain.Repo }

func (recentUses) Threads(context.Context, kernel.OwnerID, string, int) ([]catalogdomain.Thread, error) {
	return []catalogdomain.Thread{
		{ID: "t_3", Title: "Zoe"},
		{ID: "t_2", Title: "Ábel"},
		{ID: "t_1", Title: "aBEL"},
	}, nil
}

func TestUsedInIgnoresCaseAndAccentsAndKeepsNewestFirstOnTies(t *testing.T) {
	s := catalog.NewService(recentUses{}, upper{}, kernel.NewFakeClock(time.Unix(100, 0)))
	item, err := s.Item(t.Context(), "o_1", "template", "note")
	if err != nil {
		t.Fatal(err)
	}
	if len(item.UsedIn) != 3 || item.UsedIn[0].ID != "t_2" || item.UsedIn[1].ID != "t_1" || item.UsedIn[2].ID != "t_3" {
		t.Fatalf("want Ábel, aBEL, Zoe; got %v", item.UsedIn)
	}
}
