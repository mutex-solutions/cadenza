---
title: Notifications
description: Turn notifications on in the browser and the phone app, choose what they reveal, and see what the push relay carries.
---

Get told when an agent needs you, and decide what a notification may show.

**For:** anyone using the web app or the phone app.

## Why

An agent that asks a question waits for you. A notification shortens that wait, but a lock screen is public, so Cadenza keeps what the agent wrote off it by default.

## Before you start

- **Browser notifications** need your server on HTTPS; browsers refuse them on plain `http://`. For a Local mode server, `tailscale serve` is one way to get HTTPS.
- **iPhone** needs iOS 16.4 or later, and Cadenza added to the Home Screen.
- **The phone app** needs a build set up for push. The `cadenza-android-arm64.apk` from the releases page is not: it shows new questions while it is open. To change that, see [Push notifications for your server](../self-host/push-notifications.md).

## Steps

### In the browser

1. On iPhone, first tap Share, then **Add to Home Screen**, and open Cadenza from there.
2. Open **Settings → Notifications** and turn on **Browser notifications**. Allow them when the browser asks.
3. Press **Send a test notification**. It says "Sent. It should arrive within a few seconds."

### In the phone app

1. Open **Settings → Notifications** and tap **Turn on**.
2. Tap **Send a test**.

### Choose what notifies you

These settings are saved on your server, so every device follows them.

- Four switches choose the kinds: an agent asks a question, wants your OK, wants to read or publish something of yours, or publishes something.
- **Private titles** is on by default. Lock screens show a line such as "Claude Code asks a question · vm-03", never what the agent wrote.
- **Quiet hours**, off by default, holds notifications back, 22:00 to 07:00 unless you change it, then sends one summary when they end.

A notification opens a request. It never approves one.

![Settings → Notifications: Browser notifications, Send a test notification, a switch for each kind, Private titles on and Quiet hours off](../images/notifications-settings.webp)

## What the relay carries

Official phone app builds receive push through a relay at `push.mutex.solutions`, run by Mutex Solutions. Your server tells the relay only this:

- which phone, as a sealed handle
- the kind of notification
- an id
- a badge count

The relay never receives titles or text, and refuses a message that contains any. The phone then fetches the details from your own server. Browser notifications do not use the relay: your server sends them to your browser's push service itself.

## Turn notifications off

- **On one device:** turn off **Browser notifications**, or tap **Turn off** in the phone app.
- **For one kind:** turn off its switch in **Settings → Notifications**.
- **For a device you no longer use:** press **Remove** on its row in the web app.
- **For a whole server you run:** set [`CADENZA_PUSH_RELAY`](../reference/configuration.md) to `off`. See [Push notifications for your server](../self-host/push-notifications.md) for what still works afterwards.

## Check it worked

The test notification arrives within a few seconds. In the web app, the device's row shows when a notification was last delivered. The phone app lists recent notifications with their status under the buttons.

## Next

- [Answer a question](../use/answer-a-question.md)
- [Push notifications for your server](../self-host/push-notifications.md)
- [Security model](../concepts/security-model.md)
