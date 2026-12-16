# LAN discovery

Cadenza servers advertise themselves on the local network so the apps can list nearby servers and machines
without a typed address (issue #149). Discovery only suggests a server's LAN address; pairing or signing in
still goes through the existing code and consent flow. Nothing is trusted automatically.

## Protocol

- UDP IPv4 multicast, group `239.255.77.77`, port `53320`, TTL `1` (link-local, never routed off the network),
  datagrams at most `2048` bytes, version `"cadenza":1`.
- **Probe** (app to the group, every 2 s):
  `{"cadenza":1,"type":"probe","nonce":"<base64url>"}`
- **Announce** (server to the group on start, every 10 s, and unicast to a probe's sender):
  `{"cadenza":1,"type":"announce","server_id":"<stable id>","name":"<hostname>","mode":"local"|"public","url":"http://<lan-ip>:<port>","version":"<release>"}`

## What is announced, and from where

Only these five fields leave the server: `server_id` (a random stable id kept in the server settings, not an
owner id or secret), `name` (the computer's host name, or `Cadenza` if unavailable), `mode`, `url`, and
`version`. No secrets, keys, content, email addresses, user names or pairing codes are ever multicast.

The `url` is the address LAN peers reach this server at:

- `CADENZA_ADDR=:8080` or `0.0.0.0:8080`: one URL per up multicast IPv4 interface, using that interface's LAN
  address (`http://192.168.1.5:8080`), sent on that interface;
- a specific non-loopback listen IP: `http://<that-ip>:<port>`;
- `CADENZA_PUBLIC_URL` is **not** used (behind Caddy or a hosted proxy it names the public host, not the LAN
  address);
- a loopback-only listen address (`127.0.0.1`, `localhost`, `::1`) skips discovery entirely. Tests can set
  `AllowLoopback` directly on the announcer.

The socket listens on UDP `53320` with address reuse so several local servers or processes can share the
port, joins the group on every up multicast IPv4 interface, and sends with link-local TTL `1`. The server
answers probes from private or loopback source IPs only; public and link-local sources are ignored. Probe
reply rate: at most one per source IP per `500 ms`. Incoming messages are strictly validated: `cadenza` 1,
the known type, bounded fields, no unknown JSON fields, and for announces an `http(s)` URL with a host and no
userinfo. Malformed messages are ignored. Servers answer probes only and ignore announces (including their own
echo).

If multicast cannot be opened or joined (for example a container with no multicast interface), the server logs
one warning and keeps running without discovery.

## Pair dialog and pending pairings

The web **Pair a machine** dialog polls `GET /v1/discover/pending` while open. That owner/admin authenticated
call lists this server's pending, unexpired pairings (`id`, `code`, `name`, `hostname`, `expires_at`); codes
are only ever returned over this authenticated API, never multicast. The dialog shows a **Waiting on this
network** list with machine name/hostname, the code in mono for checking the machine's terminal, and an
Approve button; approving uses the same pairing flow and still requires the owner's click. The manual code form
and pairing links behave as before.

## Turning it off

`CADENZA_DISCOVERY=off` disables discovery; unset or `on` enables it (default). See
[Self-hosting](self-hosting.md#configuration).

## Auditing and manual smoke

The module lives in `internal/infrastructure/discovery`; its `AGENTS.md` has the file map and security rules.
The protocol rules are pure and tested without sockets in `protocol_test.go`; lifecycle, rate limiting and
shutdown are tested with a fake transport and fake ticker in `announcer_test.go`; URL/loopback rules are in
`targets_test.go`; the real UDP socket is in `transport/socket.go` with `transport/socket_test.go`.

To try the real socket locally, run two servers on different ports with separate data folders (bind `:port`, not
loopback), then probe the network and print every announcement:

```sh
CADENZA_ADDR=:18080 CADENZA_DATA_DIR=~/.cache/cadenza-build/lan1 CADENZA_PUSH_RELAY=off ./bin/cadenza-server
CADENZA_ADDR=:18081 CADENZA_DATA_DIR=~/.cache/cadenza-build/lan2 CADENZA_PUSH_RELAY=off ./bin/cadenza-server

# third terminal: send a probe and list what answers for two seconds
go test -tags discovery_smoke ./internal/infrastructure/discovery/transport -run TestSmokeProbe -v
```

`go test -tags discovery_smoke ./internal/infrastructure/discovery/transport -run TestSmokeAnnouncers -v` starts
two announcers itself and checks that a probe receives both announcements. Both smoke tests are manual
(`discovery_smoke` build tag) and skipped by `make check`.
