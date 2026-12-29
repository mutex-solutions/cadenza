package infrastructure

import (
	"context"
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery/mdns"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/discovery/transport"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// discoveryServerID is the stable, non-secret id LAN peers see for this server.
const discoveryServerID = "discovery_server_id"

// NewDiscovery builds the LAN announcer, or nil when discovery is off or
// cannot be configured; discovery is best-effort and never stops the server.
func NewDiscovery(ctx context.Context, s Settings, st sqlstore.Settings, log *slog.Logger) *discovery.Announcer {
	if !s.Discovery {
		return nil
	}
	id, err := storedSecret(ctx, st, discoveryServerID)
	if err != nil {
		log.Warn("LAN discovery unavailable; continuing without it", "error", err)
		return nil
	}
	ann, err := discovery.New(discovery.Config{ServerID: id, Name: s.ServerName, Mode: s.Mode, Version: s.Version,
		Addr: s.Addr, Log: log, Open: transport.Listen, Advertise: advertiseMDNS})
	if err != nil {
		log.Warn("LAN discovery unavailable; continuing without it", "error", err)
		return nil
	}
	return ann
}

// advertiseMDNS announces the server as _cadenza._tcp on its LAN interfaces,
// as soon as it has one.
func advertiseMDNS(ctx context.Context, s discovery.MDNSService) error {
	return mdns.Advertise(ctx, mdns.Service{Name: s.Name, Port: s.Port, ID: s.ID, Mode: s.Mode, Version: s.Version}, discovery.AnnounceInterval)
}
