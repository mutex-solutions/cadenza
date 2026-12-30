# LAN discovery: protocol and audit notes

For maintainers and auditors. How to use it is in [phone discovery](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/#phone-discovery).

Cadenza servers advertise themselves on the local network so the apps can list nearby servers
without a typed address (issue #149). Discovery only suggests a server's LAN address; pairing or signing in
still goes through the existing code and consent flow. Nothing is trusted automatically.

## mDNS (`_cadenza._tcp`)

Beside the UDP protocol below, the server advertises itself over multicast DNS as `_cadenza._tcp` on its LAN
interfaces (not docker, bridge, VPN or loopback ones), with the TXT record `cadenza=1`, `id` (the same `server_id`),
`mode` and `version` (`internal/infrastructure/discovery/mdns`, `github.com/brutella/dnssd`). It shares port 5353
with avahi or the macOS responder. While there is no such interface yet, the server looks again every 10 seconds. The
same `CADENZA_DISCOVERY` switch turns both off.

The apps browse it with the platform's own service discovery: `NsdManager` on Android, Bonjour (`NWBrowser`) on
iOS, which needs `NSBonjourServices` and the local network permission but not Apple's multicast entitlement. A
resolved service becomes the same announce map as UDP, so the app dedupes by `server_id`. The phone reports
"couldn't look" only when both paths failed.

## Protocol (UDP)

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

Who is signed in hears the same `server_id` from `/api/v1/me` and `/api/v1/version`. The apps keep it beside the account,
to tell a server set up anew at an address from the one before. It only tells servers apart and proves nothing.

The `url` is the address LAN peers reach this server at, and its host is always a private (RFC 1918) IPv4
literal: never a public, carrier-grade NAT (`100.64.0.0/10`) or link-local address and never a `.local` host
name. The phone app accepts only private, link-local or `.local` announced hosts, so everything the server
announces is reachable by it:

- `CADENZA_ADDR=:8080` or `0.0.0.0:8080`: one URL per up multicast IPv4 interface whose address is private
  (RFC 1918), using that interface's address (`http://192.168.1.5:8080`), sent on that
  interface; public, carrier-grade NAT and link-local interface addresses are ignored;
- a specific non-loopback listen IP: `http://<that-ip>:<port>` when that address is private (RFC 1918);
  any other listen address skips discovery;
- `CADENZA_PUBLIC_URL` is **not** used (behind Caddy or a hosted proxy it names the public host, not the LAN
  address);
- a loopback-only listen address (`127.0.0.1`, `localhost`, `::1`) skips discovery entirely. Tests can set
  `AllowLoopback` directly on the announcer.

The socket listens on UDP `53320` with address reuse so several local servers or processes can share the
port, joins the group on every up multicast IPv4 interface, and sends with link-local TTL `1`. It re-lists
the interfaces and joins any new ones on every 10-second tick, so a server started before its network is up
or after a DHCP address change picks up the current LAN address without a restart. With systemd, order the
unit after the network (`After=network-online.target` and `Wants=network-online.target`) so the first
announcement already has the LAN address.

The server answers probes from private or loopback source IPs only; public and link-local sources are
ignored. A probe is answered only with the announcement for the interface whose private prefix contains its
source; a probe from any other network gets no reply rather than another interface's address. Probe reply rate: at most one per source IP per `500 ms`, and the rate-limit map refuses new sources
once it is full (expired entries are pruned first). Incoming messages are validated for `cadenza` 1, the
known type and bounded fields; announces must use an `http(s)` URL with a host and no userinfo and reject
unknown JSON fields, while probes ignore unknown fields so a newer app can add one before servers understand
it (the 2048-byte size limit still applies). Malformed messages are ignored. Servers answer probes only and
ignore announces (including their own echo).

If multicast cannot be opened or the announcement cannot be configured (for example a container with no
multicast interface or an invalid server name), the server logs one warning and keeps running without
discovery.

## Pair dialog and pending pairings

The web **Pair a CLI** dialog polls `GET /api/v1/discover/pending` while open. That owner/admin authenticated
call lists this server's pending, unexpired pairings (`id`, `code`, `name`, `hostname`, `expires_at`) that
started from a private or loopback address, at most 50, oldest first. `POST /api/v1/pair` is public, so pairing
records at start whether the source address was private; a pairing started from a public source never appears
in the one-click list (its code can still be typed in manually). One source address adds at most 3 rows per
10-minute window (counted in memory; the address is not stored; an IPv6 /64 counts as one source), which
limits how far one host on the network can push the real machine off the list. It is a limit, not a
guarantee: a host with many IPv4 aliases can still fill the list, so check the code on the machine's terminal,
or type it, as always. Further pairings from a source still work by typing the code. The source is the
connection's peer address; a forwarding header counts only when the peer is in `CADENZA_TRUSTED_PROXIES`.
Behind a reverse proxy without `CADENZA_TRUSTED_PROXIES` every client is the proxy's address, so all clients
share one share of 3 rows. When the list is full the dialog says more machines are waiting and points to the
code form. The list is hidden in Public mode and for non-admin accounts,
and the dialog stops polling if the API answers 401/403. When two waiting rows share a name, the dialog warns
clearly and marks both rows, because codes — not names — identify the machine: check the code on the machine's
terminal before approving.

Codes are only ever returned over this authenticated API, never multicast. The dialog shows a **Waiting on this
network** list with machine name/hostname, the code in mono for checking the machine's terminal, and an Approve
button; approving uses the same pairing flow and still requires the owner's click. The manual code form and
pairing links behave as before.

## Turning it off

When `CADENZA_DISCOVERY` is unset, its default comes from the mode the server **starts** in: `on` in Local mode,
`off` in Public mode (a Public server behind a TLS proxy must not announce a cleartext LAN URL by accident).
The announced `mode` is that start-up mode too, as is `mode` in `GET /api/v1/version`. Switching mode in
**Settings → Server mode** changes the discovery default and the announced mode only after a restart; the
waiting list in the pair dialog follows the switch at once. Set `CADENZA_DISCOVERY=on` to opt in explicitly in
Public mode, or `CADENZA_DISCOVERY=off` to disable discovery in any mode. In a container the default is `off`
too: its own addresses (Docker's bridge network) are no use to a phone, so the server neither announces nor
lists them, and shows `CADENZA_PUBLIC_URL` instead. `CADENZA_DISCOVERY=on` there says the container shares the
host's network. See
[Configuration](../reference/configuration.md).

## Docker

With Docker's default bridge network (`-p 8080:8080`) the container sits on its own private network: multicast
from the LAN never reaches it and its announcements name the container's address, so apps on the LAN do not
see the server. On Linux run the container with `--network host` (and no `-p`) for discovery to work; on
Docker Desktop (macOS, Windows) host networking does not reach the LAN, so type the server address in the app
instead.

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
