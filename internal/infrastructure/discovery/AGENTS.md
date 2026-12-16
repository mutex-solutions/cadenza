# internal/infrastructure/discovery

Local-network auto-discovery for the apps (issue #149): a Cadenza server answers UDP IPv4 multicast probes
and announces itself so an app on the same network can find it without a typed address. No dependencies beyond
the standard library. The user-facing and audit note is [docs/lan-discovery.md](../../../docs/lan-discovery.md).

## Protocol (`protocol.go`)

- Multicast group `239.255.77.77`, UDP port `53320`, TTL `1`, datagrams at most `2048` bytes, `"cadenza":1`.
- Probe (app to the group, every 2 s): `{"cadenza":1,"type":"probe","nonce":"<base64url>"}`.
- Announce (server to the group on start, every 10 s, and unicast to the probe's sender):
  `{"cadenza":1,"type":"announce","server_id":"<stable id>","name":"<display name>","mode":"local"|"public","url":"http://<lan-ip>:<port>","version":"<release>"}`.
- Decode is strict: bounded fields, unknown JSON fields rejected, URL must be http(s) with a host and no
  userinfo, mode local or public, nonce base64url. Malformed datagrams are ignored, never answered.
- An announcement never carries secrets, keys, content, email addresses, user names or pairing codes.

## Security rules (`announcer.go`, `config.go`, `targets.go`)

- Only private or loopback source IPs are answered (`netip.Addr.IsPrivate` or `IsLoopback`); loopback is
  allowed only so local development and tests work. Public and link-local sources are ignored.
- Probe replies are rate-limited to one per source IP per `500 ms`.
- The server only answers probes. Announcements (including its own echo) are validated and ignored.
- The announced `url` is built from `CADENZA_ADDR` and the local multicast IPv4 interfaces; it is never
  `CADENZA_PUBLIC_URL`, which behind a reverse proxy names a public host. A loopback-only listen address skips
  announcing unless tests set `AllowLoopback`.
- Failure to open or join multicast logs one warning and returns; it never stops the server.
- Pairing codes are never on the network. The authenticated `GET /v1/discover/pending` owner call is the only
  way the pair dialog reads them, and approving still requires the owner's click.

## Map

| File | What it does |
|---|---|
| `protocol.go` | Pure rules: constants, `Message`, encode/decode/validate; no I/O. |
| `config.go` | `Config`, defaults, validation, `New`; `Ticker` test seam. |
| `ports.go` | Consumer-side `Transport` and `Packet` interfaces. |
| `announcer.go` | Lifecycle: open transport, start/tick announcements, answer probes, rate limit, shutdown. |
| `targets.go` | Builds the LAN URL per interface from the listen address; loopback/skip rules. |
| `transport/socket.go` | Real UDP socket: address reuse, TTL 1, join on every up multicast IPv4 interface. |
| `transport/socket_*.go` | Per-OS `setsockopt` helpers (reuse, TTL, loopback, interface, join). |

`CADENZA_DISCOVERY` is parsed only in `internal/app/config_discovery.go`, put in `infrastructure.Settings`,
and wired to `discovery.New` by `internal/infrastructure/discovery.go` in `infrastructure/provider.go`.

## Tests and smoke

```sh
go test -race ./internal/infrastructure/discovery/...
# manual real-socket smoke (not part of make check):
go test -tags discovery_smoke ./internal/infrastructure/discovery/transport -run TestSmoke -v
```

Unit tests use a fake transport and fake ticker (no sockets, no sleeps). `transport/smoke_test.go` is
build-tagged `discovery_smoke`; see `docs/lan-discovery.md` for the two-server recipe.
