package infrastructure

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestNewDiscoveryIsBestEffort(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	bad := Settings{Discovery: true, ServerName: strings.Repeat("x", 129), Mode: "local", Version: "test", Addr: ":8080"}
	if ann := NewDiscovery(bad, "s", log); ann != nil {
		t.Fatal("an invalid announcement name built an announcer")
	}
	if !strings.Contains(logs.String(), "LAN discovery unavailable") {
		t.Fatalf("missing warning: %s", logs.String())
	}
	if ann := NewDiscovery(Settings{Discovery: false}, "s", log); ann != nil {
		t.Fatal("disabled discovery built an announcer")
	}
	good := Settings{Discovery: true, ServerName: "box", Mode: "local", Version: "test", Addr: ":8080"}
	if ann := NewDiscovery(good, "s", log); ann == nil {
		t.Fatal("valid discovery did not build an announcer")
	}
}
