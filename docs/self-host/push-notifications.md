---
title: Push notifications for your server
description: How a self-hosted server delivers notifications to browsers and phone apps, what the push relay carries, and how to turn it off or replace it.
---

Choose how your server's notifications reach browsers and phones.

**For:** anyone running a Cadenza server.

## Why

Browsers and phones receive push through their makers' services. Anyone can use the browsers' services, so your server sends browser notifications itself. Only the app's publisher can send to the official phone apps, so those notifications go through a relay. The relay passes on a signal, never content.

## Before you start

- Your server is on HTTPS. Browsers refuse push on plain `http://`. For Local mode, see [Deploy for yourself](deploy-for-yourself.md#https-on-your-own-network).
- The person who wants notifications has turned them on. See [Notifications](../devices/notifications.md).

## Browsers: Web Push

You don't need an outside account. The server creates its Web Push keys the first time it starts and keeps them in the database, so they are in your backups.

1. Set [`CADENZA_VAPID_SUBJECT`](../reference/configuration.md) to a contact address, for example `mailto:you@example.com`. Push services use it to reach you about problems.
2. Optional: [`CADENZA_WEBPUSH_SERVICES`](../reference/configuration.md) narrows the push hosts that a browser subscription may point at. By default those are the Chrome, Firefox, Safari and Edge services.

## Official phone apps: the relay

Official app builds get push through the relay at [`CADENZA_PUSH_RELAY`](../reference/configuration.md), which defaults to `https://push.mutex.solutions`. Mutex Solutions runs it.

1. The app gives its native push token to the relay, not to your server. In return it gets a sealed handle that works only for your server, and the app passes that handle to your server.
2. Each push your server sends contains exactly six fields: the handle, the kind, an id, a badge count, a timestamp and a version. The server signs it with a key it created on first start. The relay refuses any other field.
3. The relay forwards the kind, id and badge to Apple or Google. The phone then fetches the details from your server.

**The relay never sees** titles, text, what an agent wrote, names or your server's address book. **It does see** your server's public key, the phone's push token and platform, and when and how often your server sends. A handle lasts 90 days, and the app renews it.

The `cadenza-android-arm64.apk` on the releases page is built without push credentials. It gets no push from any route, and shows new questions only while it is open.

## Turn the relay off

```sh
CADENZA_PUSH_RELAY=off
```

Browser notifications keep working. Official phone apps get no push. Turn the relay off for restore drills and for any server that must never contact an outside service.

## Use your own route

- **Your own relay:** the relay is open source in `client/services/relay` and runs on Cloudflare Workers. Point `CADENZA_PUSH_RELAY` at it. It only helps an app build that carries your own push credentials.
- **Your own Android build, direct:** set `CADENZA_EXPO=1` (with `CADENZA_EXPO_ACCESS_TOKEN` if your Expo project needs it), or `CADENZA_FCM_SERVICE_ACCOUNT_FILE`. You must also set `CADENZA_PUSH_RELAY=off`, because the app prefers the relay whenever the server offers one.
- **UnifiedPush:** the server can deliver to a UnifiedPush distributor such as ntfy, but the shipped apps don't register one yet. The distributor must have a public address.

## Links that open your own app

To have links open your own app build directly, set `CADENZA_ANDROID_APP_ID` and `CADENZA_ANDROID_CERT_SHA256` (Android) or `CADENZA_APPLE_APP_ID` (iOS). Until then, the files under `/.well-known/` answer 404.

## Check it worked

In **Settings → Notifications**, press **Send a test notification**. It should arrive within a few seconds. The device's row shows when a notification was last delivered. One account can get notifications on up to 20 devices.

## Next

- [Notifications](../devices/notifications.md)
- [Security model](../concepts/security-model.md)
- [Configuration](../reference/configuration.md)
