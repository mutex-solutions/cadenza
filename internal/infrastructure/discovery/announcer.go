package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

// maxReplySources bounds the per-source reply rate limiter's memory.
const maxReplySources = 1024

// Announcer answers probes and announces one server on the local network.
type Announcer struct {
	cfg       Config
	now       func() time.Time
	newTicker func(time.Duration) Ticker
	targets   []target
	lastReply map[string]time.Time
	warnOnce  sync.Once
	// modeNow is the server's mode as it is now (FollowMode); nil keeps cfg.Mode.
	modeNow func() string
}

// FollowMode makes announcements use the mode now returns, so a mode change
// needs no restart. Call it before Run.
func (a *Announcer) FollowMode(now func() string) { a.modeNow = now }

// mode is the mode to announce: the current one when it is valid.
func (a *Announcer) mode() string {
	if a.modeNow != nil {
		if m := a.modeNow(); m == "local" || m == "public" {
			return m
		}
	}
	return a.cfg.Mode
}

type target struct {
	iface  netip.Addr
	prefix netip.Prefix
	data   []byte
}

// Run announces the server until ctx ends, answering probes with a unicast
// announcement. If the transport cannot open or configure it logs one warning
// and returns; with no private interface yet it keeps running and retries on
// each tick.
func (a *Announcer) Run(ctx context.Context) {
	if !a.cfg.AllowLoopback && IsLoopbackListen(a.cfg.Addr) {
		return
	}
	// Advertising can still work when the UDP transport fails to open.
	var mdns sync.WaitGroup
	defer mdns.Wait()
	a.advertise(ctx, &mdns)
	tr, err := a.cfg.Open(ctx)
	if err != nil {
		a.warn("LAN discovery unavailable; continuing without it", err)
		return
	}
	var closeOnce sync.Once
	closeTr := func() {
		closeOnce.Do(func() {
			if err := tr.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				a.cfg.Log.Debug("closing LAN discovery socket", "error", err)
			}
		})
	}
	defer closeTr()
	targets, err := a.buildTargets(tr.Interfaces())
	if err != nil {
		a.warn("LAN discovery unavailable; continuing without it", err)
		return
	}
	a.targets = targets
	if len(targets) > 0 {
		a.sendMulticast(tr)
	} else {
		a.warn("LAN discovery has no private LAN address yet; will retry", errors.New("no private IPv4 interface"))
	}
	ticker := a.newTicker(AnnounceInterval)
	defer ticker.Stop()
	packets := make(chan Packet)
	recvErr := make(chan error, 1)
	recvDone := make(chan struct{})
	go a.receiveLoop(ctx, tr, packets, recvErr, recvDone)
	a.serve(ctx, serveState{tr: tr, ticks: ticker.Chan(), packets: packets, errc: recvErr, closeTr: closeTr, recvDone: recvDone})
}

// tick re-reads the transport's interfaces and announces on any current
// targets, so a server started before its network is up or after a DHCP
// change picks up the current LAN address without a restart.
func (a *Announcer) tick(tr Transport) {
	targets, err := a.buildTargets(tr.Interfaces())
	if err != nil {
		a.warn("LAN discovery unavailable; continuing without it", err)
		return
	}
	a.targets = targets
	if len(targets) > 0 {
		a.sendMulticast(tr)
	}
}

type serveState struct {
	tr       Transport
	ticks    <-chan time.Time
	packets  <-chan Packet
	errc     <-chan error
	closeTr  func()
	recvDone <-chan struct{}
}

func (a *Announcer) warn(msg string, err error) {
	a.warnOnce.Do(func() { a.cfg.Log.Warn(msg, "error", err) })
}

func (a *Announcer) buildTargets(ifaces []netip.Prefix) ([]target, error) {
	places, err := targetsFor(a.cfg.Addr, ifaces, a.cfg.AllowLoopback)
	if err != nil {
		return nil, err
	}
	out := make([]target, 0, len(places))
	mode := a.mode()
	for _, p := range places {
		m := Message{Cadenza: ProtocolVersion, Type: TypeAnnounce, ServerID: a.cfg.ServerID, Name: a.cfg.Name,
			Mode: mode, URL: p.url, Version: a.cfg.Version}
		data, err := m.Encode()
		if err != nil {
			return nil, err
		}
		out = append(out, target{iface: p.iface, prefix: p.prefix, data: data})
	}
	return out, nil
}

func (a *Announcer) sendMulticast(tr Transport) {
	for _, t := range a.targets {
		if err := tr.SendMulticast(t.data, t.iface); err != nil {
			a.warn("LAN discovery announce failed", err)
		}
	}
}

func (a *Announcer) receiveLoop(ctx context.Context, tr Transport, packets chan<- Packet, errc chan<- error, done chan<- struct{}) {
	defer close(done)
	for {
		p, err := tr.Receive()
		if err != nil {
			select {
			case errc <- err:
			default:
			}
			return
		}
		select {
		case packets <- p:
		case <-ctx.Done():
			return
		}
	}
}

func (a *Announcer) serve(ctx context.Context, s serveState) {
	for {
		select {
		case <-ctx.Done():
			s.closeTr()
			<-s.recvDone
			return
		case <-s.ticks:
			a.tick(s.tr)
		case p := <-s.packets:
			reply, to, ok := a.handle(p, a.now())
			if !ok {
				continue
			}
			if err := s.tr.SendUnicast(reply, to); err != nil {
				a.warn("LAN discovery reply failed", err)
			}
		case err := <-s.errc:
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				a.warn("LAN discovery stopped", err)
			}
			s.closeTr()
			<-s.recvDone
			return
		}
	}
}

// handle validates one received datagram and returns the reply to send, if
// any. Announcements are validated and ignored: this server only answers
// probes, so it also ignores its own echoed announcements.
func (a *Announcer) handle(p Packet, now time.Time) ([]byte, netip.AddrPort, bool) {
	src := p.From.Addr().Unmap()
	if !src.IsValid() || (!src.IsPrivate() && !src.IsLoopback()) {
		return nil, netip.AddrPort{}, false
	}
	m, err := Decode(p.Data)
	if err != nil || m.Type != TypeProbe {
		return nil, netip.AddrPort{}, false
	}
	// Find the target first so probes that get no reply never use a
	// rate-limit slot.
	t, ok := a.targetFor(src)
	if !ok || !a.allowReply(src, now) {
		return nil, netip.AddrPort{}, false
	}
	return t.data, p.From, true
}

func (a *Announcer) allowReply(src netip.Addr, now time.Time) bool {
	key := src.String()
	if last, ok := a.lastReply[key]; ok && now.Before(last.Add(ReplyInterval)) {
		return false
	}
	if len(a.lastReply) >= maxReplySources {
		for k, last := range a.lastReply {
			if !now.Before(last.Add(ReplyInterval)) {
				delete(a.lastReply, k)
			}
		}
		if len(a.lastReply) >= maxReplySources {
			return false
		}
	}
	a.lastReply[key] = now
	return true
}

// targetFor picks the announcement for the interface a probe arrived on. A
// probe from outside every announced prefix gets no reply rather than another
// interface's address, which the sender could not reach.
func (a *Announcer) targetFor(src netip.Addr) (target, bool) {
	for _, t := range a.targets {
		if t.prefix.Contains(src) {
			return t, true
		}
	}
	return target{}, false
}

// advertise starts the mDNS advertisement beside the UDP announcements; a
// failure is logged once and the UDP path carries on.
func (a *Announcer) advertise(ctx context.Context, mdns *sync.WaitGroup) {
	if a.cfg.Advertise == nil {
		return
	}
	host, portStr, err := net.SplitHostPort(a.cfg.Addr)
	if host != "" {
		ip, parseErr := netip.ParseAddr(host)
		if parseErr != nil || (!ip.Unmap().IsUnspecified() && !isLANAddr(ip)) {
			return
		}
	}
	port, perr := strconv.Atoi(portStr)
	if err != nil || perr != nil || port <= 0 {
		return
	}
	s := MDNSService{Name: a.cfg.Name, ID: a.cfg.ServerID, Mode: a.mode(), Version: a.cfg.Version, Port: port}
	mdns.Go(func() {
		if err := a.cfg.Advertise(ctx, s); err != nil && ctx.Err() == nil {
			a.cfg.Log.Warn("mDNS discovery unavailable; phones can still find this server over UDP or by QR code", "error", err)
		}
	})
}
