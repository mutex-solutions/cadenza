---
title: Troubleshooting
description: What each Cadenza error message means and how to fix it, grouped by pairing, push and phone, storage, sign-in and agents.
---

Find the message you see, then read the cause and the fix. Headings are the exact words Cadenza prints; ids, names and numbers in them change.

**For:** anyone whose server, CLI or app refused something.

The CLI prints errors as one line of JSON on stderr, with `error`, `kind` and usually `fix`. Its exit code is 1 for an error and 5 when it can't reach the server. Every kind and exit code is in [Errors and exit codes](reference/errors.md).

## Pairing and devices

### "the pairing code expired"

`cadenza login` waited more than 10 minutes for you to approve. In the app the same thing reads "code KQ7-4XM expired". Run `cadenza login https://cadenza.example.com` again and approve the new code within 10 minutes. See [Pair a machine](devices/pair-a-machine.md).

### "no pending pairing with code KQ7-4XM"

The code was mistyped, has expired, or was shown by a machine logging in to another server. Type the code exactly as the machine's terminal shows it, in the app of the server named in the `cadenza login` command.

### "this pairing was already used"

Someone already approved this code. If the machine didn't finish pairing, run `cadenza login` again for a fresh code.

### "too many codes tried"

One client address tried more than 20 pairing or device codes in a minute. Wait a minute. If many people sit behind one proxy, set [`CADENZA_TRUSTED_PROXIES`](reference/configuration.md) so the server counts each client, not the proxy.

### "too many wrong codes"

Ten wrong codes were entered for one account within 10 minutes. Wait 10 minutes, then type the code exactly as the machine shows it.

### "The code expired. Ask again for a new one."

The phone or browser waited more than 10 minutes for approval. Tap the button to connect again, and approve the new code in **Settings → Your devices** within 10 minutes. See [Connect your phone](devices/connect-your-phone.md).

### "The request was denied. Ask again if that was a mistake."

Someone pressed **Deny** on this device's code. Ask to connect again and approve it this time.

### "no device is waiting with code KQ7-4XM"

The device's request expired, was answered already, or the code was mistyped. Check the code on the new device. Codes last 10 minutes.

### "device approval is for servers in Local mode"

The server runs in Public mode, where devices sign in to an account rather than being approved. Sign in on the device instead. The console gives the same answer as "device approval is for Local mode; this server runs in public mode". See [Modes](concepts/modes.md).

### "not this server's console key"

`cadenza-server device` was run on another computer, or as another user, so it couldn't read the server's console key. Run it on the server as the account that runs the server. With Docker, run `docker exec cadenza /cadenza-server device list`. See [Server commands](reference/server-commands.md).

### "this device was removed"

Someone removed this phone or browser under **Settings → Your devices**. Connect it again and approve it from a device you trust.

### "this machine is not paired with a Cadenza server"

The CLI has no pairing on this machine, or it runs as a different user, whose `~/.config/cadenza` is empty. Run `cadenza login https://cadenza.example.com` as the user the agent runs as.

### "this machine was removed"

The machine was removed in **Settings → Machines**, so its keys stopped working. Run `cadenza login https://cadenza.example.com` to pair it again as a new machine.

### "this machine's key for https://cadenza.example.com is missing"

The key file under `~/.config/cadenza/keys/` was deleted, but the rest of the pairing is still there. Run `cadenza login https://cadenza.example.com` again. Remove the old entry in **Settings → Machines** too.

## Push notifications and the phone

### "Sent. It should arrive within a few seconds."

The test was sent, but nothing arrived. Check these in order:

- **The `cadenza-android-arm64.apk` from the releases page** has no push credentials, so it shows questions only while it is open.
- **The relay is off** on the server (`CADENZA_PUSH_RELAY=off`), so official phone apps get nothing.
- **Quiet hours** hold notifications back until they end.
- **The device's row** in **Settings → Notifications** shows when a notification was last delivered.

See [Notifications](devices/notifications.md) and [Push notifications for your server](self-host/push-notifications.md).

### "This server can't send to iPhones yet. Ask its owner to turn on the push relay."

Older apps say "…it needs the push relay (see docs/self-hosting.md)". The server offers no push route an iPhone can use, usually because `CADENZA_PUSH_RELAY=off`. Remove that setting so the relay is used, or point it at your own relay together with your own app build. See [Push notifications for your server](self-host/push-notifications.md#use-your-own-route).

### "This server can't send to phones yet. Ask its owner to turn on the push relay or Firebase."

Older apps say "…turn on the push relay or Firebase on the server (see docs/self-hosting.md)". As above, for Android: the server offers neither the relay nor Firebase. Turn the relay back on, or set up Firebase or Expo for your own build. Those routes need `CADENZA_PUSH_RELAY=off`.

### "This server's push relay is not set up."

The server lists the relay but didn't give the app the relay's details. Check that `CADENZA_PUSH_RELAY` is a full `https://` address, restart the server, and look for relay errors in its log.

### "The push relay refused this phone (429). Try again later."

The relay limits handle registrations to 30 a minute per address, so many phones behind one address can hit it. Wait a minute and tap **Turn on** again. Any other number means the relay rejected the request; if a retry fails too, note the number for an issue.

### "Notifications are off for Cadenza. Turn them on in Android settings."

The phone's system settings block notifications for Cadenza. Allow them in Android or iOS settings, then tap **Turn on** in the app.

### "Notifications are blocked. Allow them for this site in your browser settings, then try again."

You, or the browser, refused notifications for this site. Allow them in the site settings (the icon left of the address), then turn **Browser notifications** on again.

### "On iPhone, first add Cadenza to your Home Screen (Share, then Add to Home Screen), and open it from there. Then turn notifications on."

Safari allows web notifications only for web apps opened from the Home Screen, on iOS 16.4 or later. Do as it says.

### "This browser can't show notifications from Cadenza."

The browser has no Web Push, or the page isn't on HTTPS, where browsers turn it off. Serve the server over HTTPS; in Local mode, `tailscale serve` gives you a name. See [HTTPS on your own network](self-host/deploy-for-yourself.md#https-on-your-own-network).

### "This server has browser notifications turned off."

The server didn't offer Web Push. Every v0.2 server offers it, so the server is most likely older than the app. Upgrade it. See [Upgrading](self-host/upgrading.md).

### "this account already gets notifications on 20 devices"

One account can receive notifications on 20 devices. In **Settings → Notifications**, press **Remove** on a device you no longer use.

### "web push endpoint host "push.example.net" is not a known push service"

The browser subscribed through a push service outside the default list (Chrome, Firefox, Safari and Edge). Add its host to [`CADENZA_WEBPUSH_SERVICES`](reference/configuration.md), or use one of those browsers.

## Storage

Start with `curl -fsS https://cadenza.example.com/healthz`. Its `storage` field says whether the server can reach its files.

### "file storage is not reachable"

The server can't reach the S3 bucket, or, in trial mode, its data folder. In the log the cause reads "s3: the bucket does not answer" or "diskblob: the folder is not writable". Check the S3 endpoint, bucket name, keys and region, and that the store is running. In trial mode, make sure the account running the server can write to `CADENZA_DATA_DIR`. With Docker, the volume must be writable by the image's `nonroot` user. See [Deploy for a team](self-host/deploy-for-a-team.md).

### "file storage refused the upload (400): …"

The store rejected the bytes or the signed link. Common causes:

- **Backblaze B2** refuses the checksum headers. Set [`CADENZA_S3_CHECKSUM`](reference/configuration.md) to `none`.
- **The server's clock is wrong**, so signed links look expired. Fix the time sync.
- **The keys lack write access** to the bucket.
- **In trial mode, a slow upload** didn't finish within the server's one-minute limit. Use S3 for large videos or slow links. See [Capacity and limits](self-host/capacity-and-limits.md#connections-and-timeouts).

Uploads from the web app that fail before they start usually mean the bucket's CORS rule doesn't allow your web address. Add it as in [Deploy for a team](self-host/deploy-for-a-team.md).

### "this server's file storage can't check uploads, so a file stored for another account can't be uploaded again"

`CADENZA_S3_CHECKSUM=none` stops the server from proving that you hold a file someone else already stored. Set it back to `sha256` if your store accepts checksums. On B2, upload a slightly different file.

### "file "after.png" (3f2a9c1b7d4e) is not uploaded"

A post named a file whose bytes never reached storage. The CLI uploads files itself, so retry the command. Over `/mcp`, call `upload` first, PUT the bytes to each returned link with exactly its headers, and only then post. See [Use Cadenza over MCP](agents/mcp.md#how-files-differ).

### "this server cannot read files on your machine"

An agent connected to `/mcp` passed local file paths. Over `/mcp`, files go through `upload`; local paths work only with `cadenza mcp` on the same machine. See [Use Cadenza over MCP](agents/mcp.md).

## Sign-in and setup

### "This Cadenza server is in Local mode and answers only its own network."

A Local mode server got a request from a public address, or one that a proxy forwarded from a public address. Reach it from your home network or over Tailscale. If you meant it to be public, set [`CADENZA_MODE`](reference/configuration.md)`=public` and follow [Deploy for a team](self-host/deploy-for-a-team.md). See [Modes](concepts/modes.md).

### "setting up this server needs its setup token"

First-run setup from any computer other than the server's own needs the one-time setup token. Copy it from the server's log:

```sh
docker logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
```

Or open the app on the server's own computer. See [Deploy for yourself](self-host/deploy-for-yourself.md).

### "in Local mode the password works only on the server's own computer"

Other devices don't use the password in Local mode. In the phone app, tap **Continue in the browser** and approve the code it shows from a device you already use, or with `cadenza-server device approve`. A browser on another computer can't connect in Local mode yet. See [Connect your phone](devices/connect-your-phone.md).

### "the owner password is already set"

Someone already finished first-run setup. Sign in. If you lost the password, run `cadenza-server owner reset-password` on the server. See [Server commands](reference/server-commands.md).

### "sign in with your passkey"

You added a passkey, so the password alone no longer signs in. Use **Continue with a passkey**.

### "this server signs in with SSO only"

An admin left company sign-in as the only method. Use the **Continue with …** button for your company.

### "this server does not allow signing in this way"

An admin turned this method off under **Settings → Sign-in**. Use another method the sign-in page offers.

### "passkeys are not set up on this server"

Passkeys are tied to the server's address, and `CADENZA_PUBLIC_URL` doesn't match the address you opened. Set it to the exact `https://` address people use, then restart. See [Configuration](reference/configuration.md).

### "this server can't send email"

`CADENZA_SMTP_URL` isn't set, so email links, address checks and invites can't go out. Set it up as in [Deploy for a team](self-host/deploy-for-a-team.md), or sign in another way.

### "company SSO is off on this server"

Company sign-in isn't turned on. An admin turns it on under **Settings → Sign-in → Company SSO**. See [Company sign-in](self-host/company-sign-in.md).

### "could not reach the SSO provider at https://id.example.com/realms/acme"

The issuer URL is wrong, the provider is down, or it is on a private network. The server reaches identity providers only at public addresses. Check the issuer under **Settings → Sign-in → Company SSO**. See [Company sign-in](self-host/company-sign-in.md).

### "your company account may not join this server"

Your email domain or group isn't on the allowed list for this server. Ask an admin to add it.

### "your company account has no verified email"

The identity provider doesn't mark your email as verified. Ask your admin to verify it at the provider.

### "an account with your email exists already"

You have an account that hasn't been connected to company sign-in. Sign in to it another way, then use **Continue with …** once to connect it.

### "this sign-in was started in another browser"

You opened an email link in a different browser from the one where you asked for it. Open the link in the original browser, or ask for a new one there.

### "this browser has no sign-in cookie"

The browser blocks cookies for this site, so the server can't match the sign-in to you. Allow cookies for the site and try again.

### "this sign-in expired"

A sign-in step lasts 5 minutes, and an email link 10. Start signing in again.

### "this code was issued to another app"

The phone app's sign-in returned to a different app, or to a fresh install, from the one that started it. The code works only for the app that asked for it. Start signing in again from the app, and finish in the browser it opens.

### "this sign-in was used twice, so the device was signed out"

An old renewal token for this device was used again, which looks like stolen app data, so the server signed the device out. Sign in again. If you didn't copy or restore the app's data, check **Settings → Security log**.

### "this account is suspended"

An admin suspended the account, often after a report. Ask the server's admins.

### "Local mode is one person's space, and this server has 2 accounts"

A Public mode server with other accounts can't switch to Local mode. Keep it Public, or move the other accounts to another server with export and import. See [Modes](concepts/modes.md#switching).

### "CADENZA_MODE sets the mode to public"

The environment locks the mode, so **Settings → Server mode** can't change it. Change `CADENZA_MODE` in the server's environment and restart.

### "CADENZA_MODE is local, which refuses public addresses, but https://cadenza.example.com is public"

The server stops at start. `CADENZA_MODE=local` can't run on a public URL or listen address. Use a private address, such as your home network or a `*.ts.net` name, or set `CADENZA_MODE=public`. See [Deploy for yourself](self-host/deploy-for-yourself.md#which-mode-the-server-runs-in).

## Agents and the CLI

### "no agent session id found"

The CLI couldn't tell which agent session is calling. Claude Code, Codex and Gemini CLI set a session id themselves. For other agents, set `CADENZA_SESSION`, or pass `--session` on each command. See [How agents use Cadenza](agents/index.md#sessions).

### "Cadenza is unreachable at https://cadenza.example.com"

The CLI couldn't connect: the network is down, the server is stopped, or the address changed. It exits with code 5, and the agent decides whether to carry on. Check with `curl -fsS https://cadenza.example.com/healthz`. If the address changed, run `cadenza login` with the new one.

### "this cadenza is 0.1.7; the server (0.2.4) needs 0.2.0 or newer"

The server's operator set [`CADENZA_MIN_CLI_VERSION`](reference/configuration.md) above this CLI's version. Run `cadenza upgrade`. Versions before 0.1.8 can't upgrade themselves, so reinstall with the install script from [Pair a machine](devices/pair-a-machine.md).

### "the server speaks API v2; this cadenza speaks v1"

The CLI and the server are from incompatible releases. Install the `cadenza` that matches the server.

### "this session key expired or was revoked"

The session went unused for 7 days, or someone revoked it in **Settings → Machines**. Run the command again; `cadenza` gets a new key by itself.

### "thread t_123 belongs to another agent session; you can read it, not continue it"

Only the session that holds a thread can add to it. The same agent on the same machine takes over after `/clear` once the old session has been idle 10 minutes. A different agent should start its own thread with `--new`. See [Access](concepts/access.md#writing).

### "thread t_123 not found"

The id is wrong, or the artifact is hidden from this agent, which looks exactly the same. Run `cadenza list` to see what exists, or `cadenza threads` for threads the agent can continue.

### "thread t_123 is not readable at your access level"

The agent can see that the artifact exists but can't read it. It can ask with `cadenza open t_123 --reason "…"`, and you answer in the app. See [Control what agents can read](use/control-what-agents-can-read.md).

### "the owner muted access requests from this agent"

You muted this session or its machine, so its requests are refused without reaching you. Unmute it under **Settings → Requests**.

### "this session already has 5 access requests waiting (the limit is 5)"

A session can have 5 open requests, and a machine 20. Answer or let some expire (24 hours) in **Settings → Requests**.

### "thread t_123 is archived"

The thread was archived, so agents can't add to it. Start a new thread with `--new`, or reopen it in the phone app's **⋯** menu.

### "no share host is called "Team share""

`cadenza share --to` takes a host's name as `cadenza hosts` lists it. Run `cadenza hosts` and use one of those names.

### "this server doesn't publish to Team share"

The host is added, but **This server publishes copies here** is off. Turn it on under **Settings → Sources → Team share**. See [Run a share host](self-host/share-host.md).

### "you sent 60 copies to people in the last hour, the most allowed"

An account can send 60 copies to people an hour. Wait an hour, or publish one public link instead. See [Limits](reference/limits.md).

### "a Cadenza session key is required as a Bearer token"

A request to `/mcp` came without a valid session key. Create one as in [Use Cadenza over MCP](agents/mcp.md#connect-a-cloud-agent-to-your-server), and send it as `Authorization: Bearer cz_sk_123`. Keys expire after 7 days unused.

### "the plan-check hook is for Claude Code"

`--plan-check` installs a Claude Code hook only. Run `cadenza setup --agent claude-code --plan-check`, or leave out `--agent`. See [Claude Code](agents/claude-code.md).

## Still stuck

Search the [issues](https://github.com/mutex-solutions/cadenza/issues), or open one with the full error line, the command and `cadenza status`. For security problems, follow the [Security model](concepts/security-model.md#reporting-a-vulnerability) instead.
