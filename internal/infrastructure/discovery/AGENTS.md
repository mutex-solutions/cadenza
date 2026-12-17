# internal/infrastructure/discovery

Local-network auto-discovery for the apps (issue #149): a Cadenza server answers UDP IPv4 multicast probes
and announces itself so an app on the same network can find it without a typed address. No dependencies beyond
the standard library. The user-facing and audit note is [docs/maintainers/lan-discovery.md](../../../docs/maintainers/lan-discovery.md).

## Protocol (`protocol.go`)

- Multicast group `239.255.77.77`, UDP port `53320`, TTL `1`, datagrams at most `2048` bytes, `"cadenza":1`.
- Probe (app to the group, every 2 s): `{"cadenza":1,"type":"probe","nonce":"<base64url>"}`.
- Announce (server to the group on start, every 10 s, and unicast to the probe's sender):
  `{"cadenza":1,"type":"announce","server_id":"<stable id>","name":"<display name>","mode":"local"|"public","url":"http://<lan-ip>:<port>","version":"<release>"}`.
- Decode validates bounded fields, URL http(s) with a host and no userinfo, mode local or public and nonce
  base64url. Announces reject unknown JSON fields; probes ignore them for forward compatibility (the size
  limit still applies). Malformed datagrams are ignored, never answered.
- An announcement never carries secrets, keys, content, email addresses, user names or pairing codes.

## Security rules (`announcer.go`, `config.go`, `targets.go`)

- Only private or loopback source IPs are answered (`netip.Addr.IsPrivate` or `IsLoopback`); loopback is
  allowed only so local development and tests work. Public and link-local sources are ignored.
- Probe replies are rate-limited to one per source IP per `500 ms`; when the map is full of recent sources new
  sources are refused rather than growing it. The target is found before a slot is charged, so probes that
  get no reply never use one.
- A probe gets the announcement for the interface whose prefix contains its source, or no reply; never
  another interface's address.
- The server only answers probes. Announcements (including its own echo) are validated and ignored.
- The announced `url` is built from `CADENZA_ADDR` and the local multicast IPv4 interfaces; its host is a
  private (RFC 1918) IPv4 literal (the phone accepts only private, link-local or `.local` hosts), never a
  public, carrier-grade NAT or link-local address and never `CADENZA_PUBLIC_URL` (behind a reverse proxy
  that names a public host). A loopback-only listen address skips announcing unless tests set
  `AllowLoopback`.
- Interfaces are re-listed on every tick, so late-starting networks and DHCP changes are picked up without a
  restart (systemd units should use `network-online.target`). Transport `Interfaces()` refreshes memberships,
  keyed by interface index because the kernel keeps one membership per interface (a second or changed address
  on a joined interface answers EADDRINUSE, treated as joined); an interface whose addresses can't be read is
  skipped, and a failed interface listing keeps the previous list for that tick.
- Discovery is best-effort: failure to open the multicast socket or configure the announcement logs one
  warning and `NewDiscovery` returns nil instead of failing `app.New`; with no private interface yet the
  announcer logs one warning and retries on each tick. It is on by default in Local mode and off by default in
  Public mode unless `CADENZA_DISCOVERY=on`.
- Pairing codes are never on the network. The authenticated `GET /v1/discover/pending` owner/admin call is the
  only way the pair dialog reads them. The list is empty in Public mode, includes only pairings started from a
  private or loopback source (at most 50, at most 3 per source address per 10 minutes, the source being the
  peer or the client a trusted proxy names), and approving still requires the owner's click; the web hides the
  list for non-admins and flags duplicate waiting names.

## Map

| File | What it does |
|---|---|
| `protocol.go` | Pure rules: constants, `Message`, encode/decode/validate; no I/O. |
| `config.go` | `Config`, defaults, validation, `New`; `Ticker` test seam. |
| `ports.go` | Consumer-side `Transport` and `Packet` interfaces. |
| `announcer.go` | Lifecycle: open transport, start/tick announcements, answer probes, rate limit, shutdown. |
| `targets.go` | Builds the LAN URL per interface from the listen address; loopback/skip rules. |
| `transport/socket.go` | Real UDP socket: address reuse, TTL 1, joins and re-lists up multicast IPv4 interfaces on each `Interfaces()` call. |
| `transport/memberships.go` | Lists up multicast interfaces and tracks group joins per interface index. |
| `transport/socket_*.go` | Per-OS `setsockopt` helpers (reuse, TTL, loopback, interface, join). |

`CADENZA_DISCOVERY` is parsed only in `internal/app/config_discovery.go`, put in `infrastructure.Settings`,
and wired to `discovery.New` by `internal/infrastructure/discovery.go` in `infrastructure/provider.go`.

## Tests and smoke

```sh
go test -race ./internal/infrastructure/discovery/...
# manual real-socket smoke (not part of make check):
go test -tags discovery_smoke ./internal/infrastructure/discovery/transport -run TestSmoke -v
# includes TestSmokeLoopbackSecondAddressStaysJoined (Linux: joins on lo via 127.0.0.1, then 127.0.0.2)
```

Unit tests use a fake transport and fake ticker (no sockets, no sleeps). `transport/smoke_test.go` is
build-tagged `discovery_smoke`; see `docs/maintainers/lan-discovery.md` for the two-server recipe.
