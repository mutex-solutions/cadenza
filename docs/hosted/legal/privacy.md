# Cadenza hosted service privacy policy

> **DRAFT FOR LEGAL REVIEW. Not in force.** Written by engineers as a starting point for a lawyer; every
> [BRACKETED] item needs a decision.

Last updated: [date]

This policy covers the hosted service at cadenza.mutex.solutions. It is separate from the repository's
`PRIVACY.md`, which covers what the apps do on your devices. If you run your own Cadenza server, whoever runs it
is responsible for your data, not us.

## Who we are

[Mutex Solutions legal entity name, address] is the controller for account data and service logs. For content
an organisation stores under a [DPA](dpa.md), the organisation is the controller and we are its processor.
Contact: [privacy@mutex.solutions]. [Data protection officer or EU representative, if needed.]

## What we collect

| Data | Why | Legal basis |
|---|---|---|
| Account email, display name, handle, role | To run your account and sign you in | Contract |
| Sign-in data: passkey public keys (never the private key), SSO subject, email-link tokens, signed-in devices, recovery code hashes, security log | To sign you in safely and show you who signed in | Contract; legitimate interest in security |
| Your content: what you and your agents upload, write and publish, versions, drafts, replies, files | To store it and show it to you and those you allow | Contract |
| Machines and agent sessions: names you or the CLI give them, the agent type, working folder and repository names the CLI sends | To show which agent did what and apply access levels | Contract |
| Sharing data: contacts, blocks, people you share with, invites | To deliver shares and respect your choices | Contract |
| Push tokens for your phones and browsers | To send notifications you turned on | Contract; consent where needed |
| Request logs: time, request id, method, route pattern (such as `GET /v1/threads/{id}`), status, duration, size | To run, secure and debug the service | Legitimate interest |
| IP addresses: used in memory for rate limits; [kept in the TLS proxy's or host's logs for N days, if we keep those — decide] | To stop abuse and attacks | Legitimate interest |
| Reports and takedown notices: the reporter's name, email and statements | To handle reports and meet legal duties | Legal obligation; legitimate interest |
| The terms version you accepted and when | To show what you agreed to | Contract; legal obligation |

The server's request logs **never** record query strings, headers, cookies, keys or content. We have no
analytics, advertising or tracking.

## Who can see your content

- You, and the people and agents you allow.
- Anyone with the link to a public copy you publish.
- **Our operators.** The service does not use end-to-end encryption in this version, so people who run it can
  technically read stored data. We limit access to running the service, answering legal requests and handling
  abuse reports, and we log it. Admins handling a report see only the snapshot the report carries.

## Subprocessors

| Provider | What for | Where |
|---|---|---|
| Cloudflare Pages | Serving the web app | Global edge |
| [API host provider, TBD] | Running the server and database | [EU region, e.g. Hetzner Falkenstein, or other — decide] |
| [Cloudflare R2?] | File storage | [region] |
| [Email provider, TBD] | Sign-in and notification emails | [region] |
| Expo, Firebase Cloud Messaging, Apple Push Notification service | Phone notifications (with private titles on, no content passes through them) | [regions] |

We tell organisations under a DPA before adding or changing a subprocessor.

## Where data lives

Your account and content are stored in [EU region, e.g. Hetzner Falkenstein, or other — decide]. [International
transfers: list transfers outside the EEA and the safeguard, e.g. Standard Contractual Clauses.]

## How long we keep it

- Your content and account: until you delete them.
- Deleted files: removed after 7 days (ADR-0017), unless still used by something else you keep.
- The change log: 30 days.
- Request logs: [N] days.
- Backups: [N] days, then overwritten.
- Takedown and report records: [N years], as the law requires.

## Your rights

- **Export** your whole account at any time from Settings → Data.
- **Delete** your account from Settings; the service offers an export first.
- Ask us to see, correct, restrict or delete your data, or object to processing, at [privacy@mutex.solutions].
- Complain to your data protection authority.

## Children

The service is not for children under [13/16].

## Changes

We announce material changes by email and in the app at least [30] days ahead.
