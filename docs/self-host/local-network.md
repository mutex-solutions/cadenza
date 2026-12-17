---
title: Local mode and your network
description: How Cadenza servers announce themselves on your local network, what they send, and when to turn it off.
---

Let the phone app and the Pair dialog find your server on the same network, or turn that off.

**For:** anyone running a Local mode server at home or in an office network. **Since v0.2.4.**

## Why

Typing `http://192.168.1.20:8080` on a phone is tedious. Since v0.2.4, a server announces where it can be reached, so the app can list it under **Found on this network**. An announcement is only a hint: signing in, approving a phone and pairing a machine work exactly as before.

## How it works

- Discovery uses UDP multicast on group `239.255.77.77`, port `53320`, with a time-to-live of 1, so packets never leave the local network. A message is at most 2,048 bytes.
- The phone app sends a **probe** every 2 seconds while you are adding a source:

  ```json
  {"cadenza":1,"type":"probe","nonce":"q7Lx2w"}
  ```

- The server **announces** itself when it starts, every 10 seconds after that, and directly to anyone who sends a probe:

  ```json
  {"cadenza":1,"type":"announce","server_id":"…","name":"studio","mode":"local","url":"http://192.168.1.20:8080","version":"0.2.4"}
  ```

  The announcement has exactly five fields: a random id that doesn't change, the computer's host name, the mode, the address and the version. It never contains content, secrets, names, email addresses or pairing codes.

- The server answers probes only from private addresses, at most once every 500 milliseconds per address. It ignores malformed messages.

## What the server announces

- With the default `CADENZA_ADDR=:8080`, the server announces one address per network interface with a private address (10/8, 172.16/12, 192.168/16), such as `http://192.168.1.20:8080`. It answers a probe only with the address on the prober's network.
- With a specific listen address, it announces only that address, and only if it is private.
- It never announces `CADENZA_PUBLIC_URL`. Behind a proxy, that URL names the public host, not the address your neighbours can reach.
- A server that listens only on `127.0.0.1` or `localhost` doesn't announce at all.

## On or off

[`CADENZA_DISCOVERY`](../reference/configuration.md) is on by default in Local mode and off in Public mode, so a server behind an HTTPS proxy never announces a plain `http://` address by accident. The default follows the mode the server started in: after a switch under **Settings → Server mode**, restart for discovery to follow.

To turn it off, set it and restart:

```sh
CADENZA_DISCOVERY=off
```

Turn it off on a shared or untrusted network. `CADENZA_DISCOVERY=on` turns it on in Public mode.

## Check it worked

On a phone on the same Wi-Fi, open **Settings → Sources → Add a source**. The server appears under **Found on this network** with its name, a Local badge and its address. After you turn discovery off, it no longer appears.

## When the phone doesn't find the server

You can always type the address instead. The usual causes:

- **Docker's default network.** The container announces its internal address on Docker's bridge, so the announcement never reaches your network. On Linux, `--network host` instead of `-p 8080:8080` lets it through. Docker Desktop on macOS and Windows can't reach the network that way, so type the address.
- **Wi-Fi client isolation.** Guest networks and many office access points block traffic between devices, multicast included.
- **A firewall.** Allow UDP port `53320` and multicast to `239.255.77.77` on the server's computer.
- **Another network.** Announcements don't cross routers, VPNs or Tailscale. Over Tailscale, type the address.
- **Public mode.** Discovery is off unless you set `CADENZA_DISCOVERY=on`.
- **No multicast at all.** The server logs one warning and keeps running without discovery.

## The Pair dialog

The **Waiting on this network** list in **Pair a machine** doesn't use multicast. While the dialog is open, it asks your server every 2 seconds which machines started pairing from a private address and are waiting for approval: at most 50, and at most 3 new ones per address every 10 minutes. Codes come only through that signed-in request, the list warns when two machines share a name, and approving still needs your click. The list is for admins of a Local mode server. See [Pair a machine](../devices/pair-a-machine.md).

## Next

- [Connect your phone](../devices/connect-your-phone.md)
- [Deploy for yourself](deploy-for-yourself.md)
- [Security model](../concepts/security-model.md)
