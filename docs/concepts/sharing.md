---
title: Sharing
description: Why Cadenza shares frozen copies instead of access, where copies go, and how consent protects the people you send to.
---

Why sharing in Cadenza sends copies, and who decides what arrives.

**For:** anyone sharing work outside their own server, or running a server that others send to. The steps are in [Share an artifact](../use/share-an-artifact.md).

## Why copies, not access

Your server can stay private: a Local mode server answers no one on the internet. So sharing doesn't open your server. It sends a **frozen copy** of one artifact to a place others can reach. The copy holds one version, with its title, content and files. Nothing else leaves your server, and nobody reading the copy can reach the original.

## Share hosts

A share host is any Public mode server that holds copies for people who can't reach yours. It can be one you run, your company's, or the hosted service once it opens. You connect to it with a **host key** made on the host. The key only lets your server publish copies into your account there and manage those copies. Your server reaches share hosts only at public internet addresses.

A Public mode server is its own share host, so it gives out public links directly.

## Two audiences

- **A public link** (`/p/…`) opens for anyone who has it. It is read-only, has a strict content policy, asks search engines not to index it, and carries **Report this page**.
- **A copy sent to a person** (`/s/…`) opens only for that person, signed in on the server that holds it. You choose them by `@handle` or email address.

## Versions and Keep in sync

Each copy records the version it holds, and the Share dialog says whether it is up to date or behind. **Update copy** sends the latest version. With **Keep in sync** on, your server sends each new version by itself; it checks every 30 seconds. Otherwise a copy stays exactly as it was sent.

## Consent

Sending to a person needs their agreement. Without it, anyone with an account could put content in front of them.

- The first copy from someone new arrives as a **share request**. It carries no content, its title stays hidden until they choose to see it, and it never sends a notification.
- They choose **Accept this time**, **Always accept**, **Decline**, or **Block and report**. **Always accept** makes you a contact, so your later copies arrive directly. Blocking also removes what you sent.
- **Who can send to you** is anyone you accept (the default), only people you always accept, or nobody.
- **A sender never learns of a decline or a block.** Their side keeps showing the copy as **Sent**, so refusing is always safe.

The same rules protect you when someone sends to you.

## Names you can trust

Handles have 2 to 32 characters: lowercase letters, digits, dot, dash and underscore, starting with a letter or digit. That rules out most look-alike letters from other alphabets. On top of that, a request is flagged when its name or handle looks like a contact's, for example `rn` for `m` or `0` for `o`. Requests always show the handle and the server prominently.

## Invites

Sending to an email address with no account sends an invite link, open for 14 days. One account can send 20 invites a day and 60 copies to people an hour. Every invite email has a link that stops all invites to that address. A server's admin can also limit which email domains may be invited.

## Agents and sharing

Being able to read an artifact never lets an agent publish it. An agent may publish a public copy of its own work to a host where **Agents may publish here** is on. Anything else waits for your OK, and so does every send to a person. The request names the agent.

## Taking back

**Remove** takes a copy off its host, and the link stops working. A copy someone already opened or downloaded can't be recalled, and the app says so each time. Deleting or unpublishing the original leaves its copies in place, so remove the copies first.

## Next

- [Share an artifact](../use/share-an-artifact.md)
- [Run a share host](../self-host/share-host.md)
- [Security model](security-model.md)
