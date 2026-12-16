package infrastructure

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery/transport"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// discoveryServerID is the stable, non-secret id LAN peers see for this server.
const discoveryServerID = "discovery_server_id"

// NewDiscovery builds the LAN announcer, or nil when CADENZA_DISCOVERY=off.
func NewDiscovery(ctx context.Context, s Settings, st sqlstore.Settings, log *slog.Logger) (*discovery.Announcer, error) {
	if !s.Discovery {
		return nil, nil
	}
	id, err := storedSecret(ctx, st, discoveryServerID)
	if err != nil {
		return nil, fmt.Errorf("discovery server id: %w", err)
	}
	ann, err := discovery.New(discovery.Config{ServerID: id, Name: s.ServerName, Mode: s.Mode, Version: s.Version,
		Addr: s.Addr, Log: log, Open: transport.Listen})
	if err != nil {
		return nil, fmt.Errorf("LAN discovery: %w", err)
	}
	return ann, nil
}
