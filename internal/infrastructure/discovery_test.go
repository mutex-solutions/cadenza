package infrastructure

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

type failingSettings struct{}

func (failingSettings) GetSetting(context.Context, string) (string, error) {
	return "", errors.New("settings unavailable")
}

func (failingSettings) SetSetting(context.Context, string, string) error {
	return errors.New("settings unavailable")
}

func TestNewDiscoveryIsBestEffort(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.OpenWrapped(ctx, ":memory:", migrated.Driver, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	bad := Settings{Discovery: true, ServerName: strings.Repeat("x", 129), Mode: "local", Version: "test", Addr: ":8080"}
	if ann := NewDiscovery(ctx, bad, st.Settings(), log); ann != nil {
		t.Fatal("an invalid announcement name built an announcer")
	}
	if !strings.Contains(logs.String(), "LAN discovery unavailable") {
		t.Fatalf("missing warning: %s", logs.String())
	}
	logs.Reset()
	if ann := NewDiscovery(ctx, bad, failingSettings{}, log); ann != nil {
		t.Fatal("a settings failure built an announcer")
	}
	if !strings.Contains(logs.String(), "LAN discovery unavailable") {
		t.Fatalf("missing warning: %s", logs.String())
	}
	if ann := NewDiscovery(ctx, Settings{Discovery: false}, st.Settings(), log); ann != nil {
		t.Fatal("disabled discovery built an announcer")
	}
	good := Settings{Discovery: true, ServerName: "box", Mode: "local", Version: "test", Addr: ":8080"}
	if ann := NewDiscovery(ctx, good, st.Settings(), log); ann == nil {
		t.Fatal("valid discovery did not build an announcer")
	}
}
