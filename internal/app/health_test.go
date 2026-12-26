package app

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

type healthStore struct {
	infrastructure.Store
	started chan struct{}
}

func (s healthStore) Ping(ctx context.Context) error {
	select {
	case <-s.started:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s healthStore) Settings() sqlstore.Settings { return healthSettings{} }

type healthSettings struct{ sqlstore.Settings }

func (healthSettings) SetSetting(ctx context.Context, _, _ string) error { return ctx.Err() }

type slowStorage chan struct{}

func (c slowStorage) Check(ctx context.Context) error {
	close(c)
	<-ctx.Done()
	return ctx.Err()
}

func TestSlowStorageDoesNotFailTheDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(slowStorage)
		s := &Server{store: healthStore{started: started}, log: slog.New(slog.DiscardHandler)}
		h := &health{s: s, storage: started}
		start := time.Now()
		parts, ok := h.result(t.Context(), "")
		if ok || parts["storage"] != "failing" || parts["database"] != "ok" || time.Since(start) > healthTimeout {
			t.Fatalf("health after %v: %v", time.Since(start), parts)
		}
	})
}
