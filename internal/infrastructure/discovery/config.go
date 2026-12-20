package discovery

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Ticker delivers periodic ticks; tests inject their own.
type Ticker interface {
	// Chan returns the channel ticks arrive on.
	Chan() <-chan time.Time
	// Stop releases the ticker.
	Stop()
}

type systemTicker struct{ t *time.Ticker }

func (s systemTicker) Chan() <-chan time.Time { return s.t.C }
func (s systemTicker) Stop()                  { s.t.Stop() }

// Config configures an Announcer.
type Config struct {
	// ServerID is this server's stable id, never a secret.
	ServerID string
	// Name is the display name shown to people nearby, usually the host name.
	Name string
	// Mode is "local" or "public".
	Mode string
	// Version is the server release.
	Version string
	// Addr is the server's listen address, e.g. ":8080" (CADENZA_ADDR). Its
	// port and the local interfaces become the announced LAN URLs.
	Addr string
	// Log receives at most one warning; nil uses the default logger.
	Log *slog.Logger
	// AllowLoopback lets a loopback-only listen address announce, for tests.
	AllowLoopback bool
	// Open opens the packet transport. Production passes transport.Listen;
	// tests inject a fake or an error.
	Open func(context.Context) (Transport, error)
	// Now returns the current time; nil uses time.Now.
	Now func() time.Time
	// NewTicker creates the announce ticker; nil uses time.NewTicker.
	NewTicker func(time.Duration) Ticker
	// Advertise also announces the server over mDNS (_cadenza._tcp) on the
	// given interfaces until ctx ends; nil skips it. Production passes
	// mdns.Advertise.
	Advertise func(ctx context.Context, s MDNSService) error
}

// MDNSService is what the mDNS advertisement says.
type MDNSService struct {
	Name, ID, Mode, Version string
	Port                    int
}

// New validates cfg and returns an Announcer. It opens no socket until Run.
func New(cfg Config) (*Announcer, error) {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Open == nil {
		return nil, errors.New("discovery: no transport opener configured")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.NewTicker == nil {
		cfg.NewTicker = func(d time.Duration) Ticker { return systemTicker{time.NewTicker(d)} }
	}
	candidate := Message{Cadenza: ProtocolVersion, Type: TypeAnnounce, ServerID: cfg.ServerID, Name: cfg.Name,
		Mode: cfg.Mode, URL: "http://127.0.0.1:1", Version: cfg.Version}
	if err := candidate.Validate(); err != nil {
		return nil, err
	}
	return &Announcer{cfg: cfg, now: cfg.Now, newTicker: cfg.NewTicker, lastReply: map[string]time.Time{}}, nil
}
