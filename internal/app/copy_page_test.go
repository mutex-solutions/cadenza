package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The page of a copy sent to a person says after which change it was drawn,
// so its script hears of everything since.
func TestACopysPageSaysSinceWhenToListen(t *testing.T) {
	cfg, err := LoadConfig(env(composePublicEnv(t)))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close() })
	token := setupPublicOwner(t, s, srv)
	all, err := s.accounts.Accounts(context.Background(), accessdomain.SingletonOwnerID)
	if err != nil {
		t.Fatal(err)
	}
	c, err := sharing.NewCopy(kernel.OwnerID(all.Accounts[0].ID), "person", sharing.CopyContent{Title: "Plan", Version: 1}, sharing.CopyOrigin{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c.Slug = "abc"
	if err := s.store.Sharing().CreateCopy(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	batch := s.bus.Batch()
	if _, err := batch.Append(context.Background(), fixedSeq(41), eventlogdomain.Event{Kind: eventlogdomain.EventDeviceSignedIn}); err != nil {
		t.Fatal(err)
	}
	batch.Commit()

	res, body := fetch(t, srv.URL+"/s/abc", "Cookie", "__Host-"+httpapi.CookieName+"="+token)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `data-copy="`+c.ID+`" data-after="41"`) {
		t.Fatalf("page %d: %s", res.StatusCode, body)
	}
}
