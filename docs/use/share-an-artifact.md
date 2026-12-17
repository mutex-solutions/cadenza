---
title: Share an artifact
description: Make a public link to a frozen copy, send a copy to a person, keep copies in sync, and take them back.
---

Show one artifact to someone who can't reach your server.

**For:** anyone who wants a link that works anywhere, or wants to send work to a colleague.

## Why

Your server can stay private. Sharing sends a **frozen copy** of one artifact somewhere others can reach; nothing else leaves your server.

## Before you start

- For a public link: a share host added in **Settings → Sources**. See [Run a share host](../self-host/share-host.md).
- For sending to a person: they have an account on your server or on a share host you added, or an email address.

## Steps

1. Open the artifact on the web, then **⋯ → Share** (or press `s`). The dialog has three parts.

2. **Link on your server.** **Copy link** copies the artifact's own address. It works only where your server is reachable, and only for you when signed in.

3. **Public link.** Choose the **Share host**, tick **Keep in sync** if you want, and press **Publish a copy**. The copy is the version you have open; the dialog says which, for example "Sharing version 2 of 3". **Keep in sync** needs the latest version. Anyone with the link `https://share.example.com/p/…` can read it.

4. **Send to a person.** Type an **@handle** or an email address. Under **Via**, choose **This server** or a share host where they have an account, then press **Send**. Someone you haven't sent to before gets a share request first. An email address without an account gets an invite link, valid for 14 days.

5. Below, the dialog lists every copy you sent. Each one shows where it went, its state (**Public**, **Sent**, **Opened**, **Invited** or **Removed**), its version, and **up to date** or "2 versions behind".

![The Share dialog for Checkout redesign: Sharing version 1 of 1, Link on your server with Copy link, and Send to a person](../images/share-an-artifact-dialog.webp)

## Keep copies current

- **Update copy** appears on a copy that is behind. It sends the latest version.
- **Keep in sync**, on a copy, pushes each new version by itself. Turning it on for a copy that is behind first updates it to the latest version. **Settings → Sources → Keep new public copies in sync** turns it on for new public copies.

## Take a copy back

Press **Remove copy from share.example.com** on a public copy, or **Remove** on a copy sent to a person. The link stops working, but people who already saw or downloaded the copy may keep it.

Deleting or unpublishing the original doesn't remove its copies. Remove them in **Share** first.

## When someone shares with you

Copies people send you are on **Shared with you**: the library's **⋯** menu, or `h`. A share request from someone new never notifies you, and hides its title until you press **Show title**. Then choose:

- **Accept this time:** take this one copy.
- **Always accept:** take this copy and future ones from them.
- **Decline:** say no. The sender is never told.
- **Block and report:** stop them and report them to the server's admins.

Each answer has **Undo**. **Settings → People** sets **Your handle** and **Who can send to you**, and lists the people you always accept or blocked.

## When an agent shares

```sh
cadenza share t_123 --to "Team share"
```

An agent may publish its own work to a host whose **Agents may publish here** is on. Anything else, and every send to a person, waits for your OK under **Shared with you → Publish requests**, with **Allow** or **Deny**. See `share` in the [CLI reference](../reference/cli.md).

On the phone, **Share…** in a row's menu shares the link on your server through the phone's share sheet.

## Check it worked

Open the public link in a private browser window: the copy shows without signing in.

## Next

- [Sharing](../concepts/sharing.md)
- [Run a share host](../self-host/share-host.md)
- [Control what agents can read](control-what-agents-can-read.md)
