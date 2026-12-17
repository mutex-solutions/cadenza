---
title: Connect your phone
description: Add your Cadenza server to the phone app, approve the phone or sign in, and manage several servers.
---

Add your server to the phone app so you can read artifacts and answer questions away from your desk.

**For:** anyone with a running server and a phone.

## Why

The phone is where most answers happen. The app calls each server you add a source, and it can hold several: your own, your company's, and the hosted service.

## Before you start

- **Android:** install `cadenza-android-arm64.apk` from the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest).
- **iPhone:** there is no public build at v0.2.4. On a Public mode server, use the web app instead: see [Without the app](#without-the-app).
- The phone can reach the server. For Local mode that means the same network, or Tailscale. The app accepts plain `http://` addresses only on private networks.
- For Local mode, have a browser where you are already signed in.

## Steps

1. Open the app. The first time, it asks for a server straight away. Later, go to **Settings → Sources → Add a source**.

2. Choose the server. **Since v0.2.4**, servers on the same Wi-Fi appear under **Found on this network**, each with its name, a Local or Public badge and its address. Tap one to fill in **Server address**, or type the address yourself.

   A server that runs in Docker's default network, runs in Public mode, has discovery turned off, or sits on another network is not listed. Type its address; [Local mode and your network](../self-host/local-network.md) explains why.

3. Tap **Continue in the browser**. What happens next depends on the server's mode.

### Local mode: approve the phone

4. The phone shows **Approve this phone** and a code. Tapping a found server never signs you in by itself.

5. In the web app, open **Settings → Your devices → Connect a phone or browser**. Check that the code matches the phone, then press **Approve**.

   ![The Connect a phone or browser dialog: Pixel 8 wants to connect and shows a code, with Deny and Approve](../images/connect-your-phone-approve.webp)

No signed-in browser at hand? Approve from the server's console, as the account that runs the server:

```sh
cadenza-server device list
cadenza-server device approve KQ7-4XM
```

```json
{"approved": "Pixel 8", "device_id": "dv_123"}
```

With Docker, run them inside the container: `docker exec cadenza /cadenza-server device list`. See [Server commands](../reference/server-commands.md).

### Public mode: sign in

4. The browser opens your server's **Sign in** page. Use **Continue with a passkey**, an email link, or your company's sign-in. The browser then returns you to the app.

## Check it worked

The app shows your library. In Local mode, the web app lists the phone under **Settings → Your devices** as approved.

## Several sources

Add each server the same way under **Settings → Sources**. Every source has its own card, and the name you give it stays on this phone. With more than one, Settings shows notifications and devices per source.

## Remove a source

In **Settings → Sources**, tap **Remove** on its card; **Sign out** keeps the card for later. In Local mode, also remove the phone in the web app under **Settings → Your devices**, which signs it out on the server.

## Without the app

In Public mode, open your server's address in the phone's browser and sign in. If the server uses HTTPS, choose **Add to Home Screen** to get notifications too.

In Local mode the password works only on the server's own computer, and in v0.2.4 only the phone app can ask to connect. Use the app, or reach the web app from the server's computer.

## Next

- [Notifications](notifications.md)
- [Answer a question](../use/answer-a-question.md)
- [Pair a machine](pair-a-machine.md)
