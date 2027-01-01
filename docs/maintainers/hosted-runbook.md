# Hosted service runbook

For whoever is on call for cadenza.mutex.solutions. The setup is in
[deploy/hosted](../../deploy/hosted/README.md); it runs on the Kubernetes cluster, deployed by Argo CD from the
infrastructure repository, which names the namespace and workloads (`<ns>`, `<api>` and `<web>` below).

Useful at any time:

```sh
kubectl -n <ns> get pods
kubectl -n <ns> logs deploy/<api> --since=30m | grep -v '"level":"DEBUG"'
curl -fsS https://cadenza.mutex.solutions/healthz
curl -fsS -H "Authorization: Bearer $(cat /etc/prometheus/cadenza-metrics-token)" https://cadenza.mutex.solutions/metrics
```

Every error answer carries a `request_id`; search the log for it.

## Alerts

### CadenzaDown

Prometheus can't scrape the API or `/healthz` doesn't answer.

1. `curl -v https://cadenza.mutex.solutions/healthz` from outside. DNS, the tunnel or the pod?
2. `kubectl -n <ns> get pods`. If the API pod is restarting, read `kubectl -n <ns> logs deploy/<api> --previous --tail=100`.
3. "another Cadenza server is using this database": see [Writer lock held](#writer-lock-held).
4. Tunnel errors (Cloudflare 502/530): the `cloudflared` pods' logs.
5. Post on the status page if it lasts more than 5 minutes.

#### Writer lock held

Only one server may write to the database; it holds a Postgres advisory lock on a dedicated session for as long
as it runs. A starting server that finds the lock held logs
`the database writer lock is held by another session; waiting for it to be released` every 10 seconds, naming
the holder (backend pid, `application_name`, client address, state and idle time), and keeps trying for
`CADENZA_DATABASE_LOCK_WAIT` (3 minutes) before it exits with the same details and the command that ends it.

- **Another server really runs** (an overlapping rollout, more than one replica, a stray container): the holder's
  `application` is `cadenza-server` and its state changes every 15 seconds. Stop the extra one; the right one then
  starts.
- **A dead server's session** (the pod is gone, but the network between it and Postgres, such as the provider's
  NAT or load balancer, never told Postgres): the holder is `idle` and its idle time keeps growing. Postgres ends
  it by itself: the lock session has `idle_session_timeout` of 1 minute (the live server checks it every 15
  seconds), and every Cadenza session asks for TCP keepalives (30 s idle, 10 s interval, 6 probes) and a 60 s
  `tcp_user_timeout`. The waiting restart then starts without help. A running server whose own lock connection
  broke this way ends that one old session (matched by pid and start time) and takes the lock again rather than
  stopping.
- **A server that stopped with "lost the database writer lock; stopping"**: most often Postgres itself was away (a
  restart, an upgrade, a failover), and no second server runs. The server tries for some seconds to take the lock
  again, then ends on purpose, and Kubernetes, Compose or systemd starts it until Postgres answers. The `error` says
  which it was: a network error or `connection refused` means look at Postgres; only "another Cadenza server is using
  this database", with its holder, means look for a second server.
- **While Postgres is away** a call that needs the database answers `503` with the reason `database_away`, or
  `database_away_unsure` for a write that may have been stored, and the log says `the database is away` with the
  cause. What needs no database, such as the web app's own files, still answers. The apps and the CLI's waits go on
  by themselves once it is back.

Last resort, only when no Cadenza server runs (`kubectl -n <ns> get pods`) and the wait ran out: find and end the
holder in `psql` as the database owner.

```sql
SELECT l.pid, a.application_name, a.client_addr, a.state, now() - a.state_change AS idle_for, a.backend_start
FROM pg_locks l LEFT JOIN pg_stat_activity a ON a.pid = l.pid
WHERE l.locktype = 'advisory' AND l.granted AND l.objsubid = 1
  AND ((l.classid::bigint << 32) | l.objid::bigint) = 27973106520717921;  -- 0x636164656e7a61, "cadenza"

SELECT pg_terminate_backend(<pid>);
```

Ending a live server's session makes that server stop writing at once and exit; that is safe, but never do it
while two servers are meant to be running.

### WebAppDown

The web app doesn't answer. The server serves it, so follow [CadenzaDown](#cadenzadown); if only the app is broken
after a deploy, roll back (see [Rollback](#rollback)).

### HealthzFailing

`/healthz` answers `503`: the database or file storage is failing. The answer names which; the log has the cause
(`health check failed`, with the request id).

`200` with `"slow":"database"` means the database check timed out or had to wait for a lock (`health check slow`
in the log). One late check doesn't tell you whether saves are going through. Don't restart the server for it;
look at its CPU and disk if it stays. The database becomes `failing` on a database error, or after repeated late
checks and 15 seconds without a successful check or write. A successful check or a write after the last failure
clears it. The server checks only when asked. With probes every 10 to 15 seconds, a hang can take about 30 seconds
to detect. Less frequent probes can take longer.

- **database:** is managed Postgres up, reachable, not out of disk or connections? The server reconnects on its
  own once it is.
- **storage:** is R2 reachable, and are the keys still valid (rotated, expired)?

### HighErrorRate

More than 5% of requests fail with a `5xx`. Group by route:
`sum by (route) (rate(cadenza_http_requests_total{status=~"5.."}[10m]))`. Find request ids for that route in the
log. Usually the database or storage (see HealthzFailing); if it started with a deploy, roll back.

### SlowRequests

p95 over 1 s for 10 minutes (live streams and waits excluded). Check the per-route histogram, database connection
waits (DBPoolSaturated) and the API pod's CPU and memory. A sudden jump after a deploy: roll back and file an issue with
the benchmark comparison.

### Panics

A request handler panicked. The log has the stack with the request id (`level=ERROR`, `panic`). The server keeps
running. File an issue with the stack (never with user content); page only if it repeats on every request.

### DBPoolSaturated

Queries wait for a free connection. Look at `cadenza_db_in_use_connections` against
`cadenza_db_max_open_connections`, slow queries on the Postgres side, and whether the Postgres plan's connection
limit was lowered.

### BusLag

Committed changes aren't reaching apps and agents (`cadenza_bus_lag_events` over 1000 for 5 minutes). Check
`cadenza_bus_held_events` and `cadenza_bus_open_batches`: a write that never ends holds everything after it. If it
doesn't recover, restart the server (`kubectl -n <ns> rollout restart deploy/<api>`); apps catch up from the change log.

### OpenCallsRefused

One account may hold 200 live pages and waiting agents open at once; more are told to try again in 10 seconds.
`cadenza_open_calls_refused_total` counts those. Nobody reaches it by normal use, so look for a client that opens
connections in a loop: the ingress log shows which address calls `/api/v1/events/stream` or a `/wait` address most, and
`cadenza_sse_streams` how many streams are open. If it goes on, suspend the account under **Admin → Users**.

### AppSignupsFull

The phone app's sign-ups are limited to 100 an hour for the whole server and 5 for one address (an IPv6 /64), since
the app can't show Turnstile. Past 30, new addresses see "check your email" and get no code until the hour is over;
`cadenza_app_signups_refused_total` counts them, and the log has one warning an hour. Sign-in and sign-up in the
browser still work. If the new accounts look real, raise `AppSignupsPerHour` in the next release.

An address that used its 5 gets the same answer and no code. `cadenza_app_signups_refused_address_total` counts
those, and the log has one warning an hour. A shared office address can reach it. If it climbs for everybody, the
ingress is missing from `CADENZA_TRUSTED_PROXIES`, so every phone has the proxy's address.

### SignupJump

More than 50 accounts were made by open sign-up in an hour (`cadenza_accounts_created_total{by="signup"}`; invited
people and SSO are counted apart).

1. Was there a launch, a post or a talk? Then it is good news. Watch [EmailJump](#emailjump) and
   [StorageGrowingFast](#storagegrowingfast).
2. Look at the new accounts in the web app, under **Admin → Users**. Many addresses at one unknown domain, or names
   that look made up, are a script.
3. To stop it, [close sign-up](#close-sign-up).
4. Disable the bad accounts under **Admin → Users**. Check that Turnstile is on; Admin shows it.

#### Close sign-up

Set `CADENZA_SIGNUP=invite` in the API's environment and restart it. New addresses then get no account, and codes
already sent to them stop working. Existing accounts keep working and can still sign in, and invites still make
accounts. Set it back to `open` when it is over. `/api/v1/version` shows the mode in force as `signup`.

### EmailJump

The server gave the mail server more than 300 emails in an hour, sent or failed. All kinds count together: sign-in
codes, invites, address checks, and the emails about reports and takedowns. The first new
report is an email to every admin; further ones are gathered, at most one email in 15 minutes.

1. With [SignupJump](#signupjump): somebody makes accounts in bulk. Follow that section.
2. Without it: somebody may be asking for codes for addresses that are not theirs. The server's log has no client
   addresses, so find who sends those requests at the edge (Cloudflare) and block them there.
3. With open sign-up every address that asks gets an email. [Close sign-up](#close-sign-up) and only existing accounts
   get codes.
4. Many new reports under **Admin → Content reports**: the emails are about those, and closing sign-up doesn't stop
   them, since the report form needs no account. Block the senders at the edge, and check that Turnstile is on.
5. Check the mail provider's page for bounces and complaints. Too many of them can get the sender blocked.

### EmailsFailing

The mail server refused or did not answer more than 5 emails in half an hour (`cadenza_emails_total{result="failed"}`).
People may not get their sign-in codes or invites; who signs in with a passkey or a password is not affected. An email
the mail server took counts as sent, however the connection ended after it.

1. Look in the log. `/healthz` also says when the settings stop every email.
   - Every line has the step that failed and the mail server's code or why it gave none. No line has an address or
     the mail server's own words: those are in the mail server's log.
   - Sign-in codes: `sending a sign-in email failed`.
   - Copies sent, invites to them, and people told about a page: `sending an email about something shared failed`. The
     sender doesn't see it.
   - Reports: `emailing the admins about a report failed`. Counter-notices and takedowns have their own lines:
     `emailing the reporter about a counter-notice failed`, `emailing the admins about a counter-notice failed` and
     `emailing the account about a takedown failed`.
   - Account invites: `sending an invite email failed`. The person who invited also sees it in the app.
   - A removed @name: `sending the email about a removed @name failed`.
   - Not logged: a failed address check. The person who asked sees it in the app. With no line in the log it is
     this; ask for a sign-in code yourself, and if that fails too, the log says why.
2. Every email fails: is the mail provider up, is its password still valid, is its sending limit used?
3. Only some fail: the mail server refuses the addresses. With many new addresses it is a script; see
   [EmailJump](#emailjump).

### StorageGrowingFast

All accounts together store over 10 GB more than at the lowest point of the last 6 hours (`cadenza_stored_bytes`; a
file two accounts hold counts twice). Files deleted before the rise don't hide it.

1. Find who: **Admin → Users** shows what each account stores.
2. A few accounts that look like abuse: disable them. Disabling keeps their files; delete the account to remove them.
3. Real use: give the account a limit there (**Storage limit**), or lower `CADENZA_QUOTA_MB` for all accounts without
   their own.
4. Many new accounts that each store a little: [close sign-up](#close-sign-up).

The number also holds files that no longer count for anybody (they are kept) and templates and blocks, which are in the
database, not in the bucket.
Uploads that were started and never finished are not in it: compare it with the bucket's own size now and then.
One account can leave at most its storage limit and 1 GB of them a day, and without a storage limit any amount. An S3
store holds each upload to the size it was asked for.

`cadenza_stored_bytes` and `cadenza_accounts` are read once a minute. If the database can't answer in 2 seconds, both
are missing from `/metrics` until it can, and the log says so once.

### ReportWaiting

A takedown notice, an abuse report or a **Block and report** has waited a day for a decision. The owner and the
admins decide in the web app, under **Admin → Content reports**; see [Takedown notices](#takedown-notices).

A report stays open until someone decides it, also when the page is already gone (its link removed or its artifact
deleted). `reject` closes such a report.
A report about a private link (`/s/…`) is kept also when nothing was ever at that address, because the form must not
tell whether a private link exists. The log line `content reported` then says `exists=false`: `reject` it.

A report from someone on a shared artifact shows a snapshot of the version reported, not access to the whole
artifact. Taking the artifact down closes it to everyone but its owner. Taking down a share link alone only stops
people joining through that link. It does not remove people who joined already.

A **Block and report** is in the list **Reports** on the same page: open it, then dismiss it, remove the page or
suspend the account. The actions below are for the reports from the public form.

### RestoreDue

A takedown was answered with a counter-notice and the waiting period (10–14 business days) is over. Unless the
person who sent the notice told us they filed a court action, restore the content (`restore`); if they did, keep
it down for good with `uphold` and a note.

## Takedown notices

Notices come in through the form at `https://cadenza.mutex.solutions/report` (or by email to the designated agent;
enter those through the same form). The policy is the takedown draft (kept with the other legal drafts, outside this repository).

The owner and the admins decide in the web app, under **Admin → Content reports**. The same with `curl`:

```sh
API=https://cadenza.mutex.solutions
# Signed in as the owner (the web app's cookie), or with the owner's token:
curl -fsS -H "Authorization: Bearer $OWNER_TOKEN" $API/api/v1/reports
curl -fsS -H "Authorization: Bearer $OWNER_TOKEN" -H 'Content-Type: application/json' \
  -d '{"action":"disable","note":"valid copyright notice"}' $API/api/v1/reports/<id>/decide
```

Each report holds what the page showed when the report arrived (`shown`: title, summary, version and since when). Compare
it with the page as it is now: its publisher may have changed it since. `shown.seen_version` is there when the reporter
had an older version open than the one kept. In the list a long summary is cut (`shown.cut`);
`$API/api/v1/reports/<id>` has all of it. Reports from before v0.3.6 have only the address.

A page keeps 20 undecided reports; further ones are only counted, and their senders are told so. Copyright and illegal
content reports are always kept, up to 200 undecided ones for a page. The sender of the next one reads that it was not
stored and to write to `CADENZA_SUPPORT_URL`, and the log says `a legal notice was not stored`: decide what waits for
that page.

Actions: `disable` (the reported page answers `451` from now on and the uploader can send a counter-notice at
`/report/counter`), `reject` (incomplete or not credible; reply to the sender why), `restore` (bring it back after
a counter-notice and the waiting period), `uphold` (keep it down for good, for example when the sender of the notice
went to court; no counter-notice is accepted after that).

1. Is the notice complete (work, URL on our service, contact, good-faith and accuracy statements, signature)? If
   not, `reject` and ask for what's missing.
2. Copyright, malware, phishing or clearly illegal content: `disable` the same day.
3. Tell the uploader what was disabled and how to send a counter-notice.
4. Counter-notice received: the server emails the sender of the notice a link to it, which works until 30 days after your
   decision. The report then says "It was passed on to the person who reported it." If it doesn't, write to them
   yourself. RestoreDue fires when the waiting period ends.
5. Repeat infringers: suspend the account as the terms say.

## Deploy

A stable release tag publishes the image. It goes live by itself when the infrastructure repository allows that version,
so make a database dump first ([deploying hosted](deploying-hosted.md)). The server is one replica with the `Recreate`
strategy: the old server stops before the new one starts. Never start a new server next to the old one: only one server may use
the database (advisory lock), so the new one would refuse to start.

**After the first start of v0.3.8** the server answers at once and reads older artifacts for search in the background,
the last changed ones first. Until it is done, older artifacts are found by their titles, and the library says "Still
reading older artifacts" under a search. With about 4,000 artifacts on Postgres it took 4 minutes. A restart, a restore or an import
goes on where it stopped or starts again by itself, so there is nothing to run.

| In the log | Meaning |
|---|---|
| `reading older artifacts for search; until then their titles are found` | It began. |
| `reading older artifacts for search` with `read` and `left` | Once a minute. `left` falls to 0. |
| `reading artifacts for search stopped; it goes on shortly` | A warning. One is no reason to act; when it repeats, look at the database. |

An artifact that can't be read three times is named in the log and left out until the next start. Its title is found.

## Rollback

First try to fix forward: going back loses everything people did since the backup, and **opens every link that was
removed or taken down since, and every account that was disabled or deleted**. A person who deleted their account or took
back a page must not find it public again.

A release that brought no new files in `internal/infrastructure/persistence/sqlstore/schema/postgres` can be replaced by
the one before it without a restore: name exactly that release in the infrastructure repository, by a merge request, and
let Argo CD sync. Nothing opens again then. With new files there, the older release refuses the database, so follow the steps below.

**Share (schema 0070).** Going back to v0.3.9 loses the new shares and everything written since the backup.
Tell owners to check what agents already did on approvals. Before step 7, keep Hosted isolated and compare
**Who can see it**, invitations and links with the owners against the later state. Restore removals, blocks and
role changes and check automatic updates as in [Server commands](../reference/server-commands.md#go-back-to-an-earlier-version).
Do not reopen if access is uncertain.

### Going back to the backup

The same steps as for [everybody](../reference/server-commands.md#go-back-to-an-earlier-version), and the ones the
upgrade rehearsal runs. `<new>` is the release that runs now, `<old>` the one to go back to. No server runs from step 1
to step 7, so nobody can open anything early. Use the same image (v0.3.26 or later) for all three `open-links`
commands. If the list cannot check sign-ins or machines, save a fresh list from the later database before proceeding.

1. Post on the status page. Stop Argo CD from syncing the application and scale the API to 0
   (`kubectl -n <ns> scale deploy/<api> --replicas=0`). `kubectl -n <ns> get pods` must show no API pod.
2. Take a backup of the database as it is now, and save which links are open, both with `<new>` and the API's settings.
   Keep this list private like the backup. The image runs as user 65532, so the folder has to be its own.
   `before.tar.gz` is the backup from before the deploy:
   ```sh
   mkdir going-back && cp before.tar.gz going-back/ && sudo chown -R 65532 going-back
   docker run --rm --env-file <the API's settings> -v "$PWD/going-back:/out" ghcr.io/mutex-solutions/cadenza:<new> backup /out/after.tar.gz
   docker run --rm --env-file <the API's settings> -v "$PWD/going-back:/out" ghcr.io/mutex-solutions/cadenza:<new> open-links save /out/open-links.json
   ```
3. Restore the backup from before the deploy with `<old>`: `restore /out/before.tar.gz --force`. The tables of `<new>` stay
   in the schema `cadenza_before_restore`, or in the one with the highest number after that name when there are several. With a dump of the provider instead, load it into a new, empty database
   and point the settings at that one.
4. Bring back the R2 objects that were deleted since that backup, from the bucket's versions. Don't delete newer ones.
5. `open-links check /out/open-links.json` with `<new>`. Compare `links` and `accounts` with the admin log and the reports of the
   last days: a takedown you remember must be in the list.
   From v0.3.10, `open-links` checks share links and people separately. Review `shares`. If an old list warns that
   it cannot check Share, keep Hosted isolated and compare **Who can see it**, invitations and links with owners by hand.
   `missing_shares` lists access the restore lost. It is not granted again. If an invitation is pending again,
   the person must accept again. A backup before schema 0070 loses all shares on originals.
6. Run `open-links close /out/open-links.json` with `<new>`. If `access` lists `owner_password`, set a fresh one
   with `cadenza-server owner reset-password`. Run `check` again: `links`, `accounts`, `shares`, `library`, `invite_stops` and `access` must be empty.
   There must be no warning about an earlier list.
   `people_removed` counts memberships and invitations closed. People who left can accept an open link again.
   Owner removals and explicit **Can view** limits still apply. Pass notices to owners. Check roles, blocks and automatic updates.
   Decide about `older`, the links that show another text: when in doubt close them too (`close --older`).
7. Name exactly `<old>` in the infrastructure repository, let Argo CD sync, and check `/healthz` and `/api/v1/version`.
8. Open some links from step 5: each must say that it is gone. Then:
   - Delete again, under **Admin → Users**, the accounts that were deleted before. Until then their data is back.
   - Takedowns: `close` removes the page, so it answers as removed and not with `451`, and its owner can't send a
     counter-notice. Reports that came in after the backup are gone from the list; they are in `after.tar.gz`. Tell their
     senders and the owners.
   - Check agent permissions and blocks by hand. Ask people to review **Settings → Devices**.
   - People have their earlier roles and email addresses, admins too. Compare **Admin → Users** with the admin log in
     `after.tar.gz`. With a list from before v0.3.26, compare **Admin → Invites** too.
   - Go through the rest of [what to do by hand](../reference/server-commands.md#go-back-to-an-earlier-version).
9. Keep `after.tar.gz` only as long as you need it: it holds what people deleted.

If the later version's database can't be read, there is no list. Keep the service closed and ask the owner: closing
every link is then the only safe start.

Schema 0069 (public pages with an end and a switch, invites for one address, people told about a page) can't be read by
an older release. `open-links` also closes the pages that were switched off, expired or had their links reset since the
backup. A restore doesn't reach other servers that hold pages for accounts here. Before the restore, run
`host-copies <time of the backup>` with the running release and follow
[Other servers and a restore](../reference/server-commands.md#other-servers-and-a-restore). Servers that use Hosted as their share host lose what they
published here after the backup; their lists still show it.

## Restore drill (monthly)

1. Take a backup with the release's server image and the API's database and R2 settings (`backup` is safe while
   the server runs). The image has no shell or `tar`, so `kubectl cp` cannot copy out of the API pod; run it as a
   one-off job in the cluster writing to a volume you can read, or from a machine that reaches the database, into a
   folder of the image's user:
   ```sh
   mkdir drill && sudo chown 65532 drill
   docker run --rm --env-file <the API's settings> -v "$PWD/drill:/out" \
     ghcr.io/mutex-solutions/cadenza:<tag> backup /out/drill.tar.gz
   ```
2. Create a **new, empty scratch database** (never production or a second schema in it) and restore from the copied
   file with the same image and only scratch settings (clear `CADENZA_*` from the environment; pass an explicit
   scratch `CADENZA_DATABASE` and data dir):
   ```sh
   docker run --rm -v "$PWD/drill/drill.tar.gz:/drill.tar.gz:ro" \
     -e CADENZA_DATABASE='<scratch url>' -e CADENZA_DATA_DIR=/tmp/cadenza-drill \
     ghcr.io/mutex-solutions/cadenza:<tag> restore /drill.tar.gz
   ```
3. Restore the R2 snapshot matching that backup into a **separate scratch bucket** — never point the scratch server
   at the production R2 bucket, because a scratch server runs the sweep and can delete objects. Start a separate
   server on another port with a clean environment pointed only at the scratch database and scratch bucket, with
   outbound integrations isolated (no SMTP, `CADENZA_PUSH_RELAY=off`, `CADENZA_UPDATE_CHECK=off` because the restored
   database has the production server's update check id, no Expo/FCM credentials, outbound network blocked from share
   hosts), open a few artifacts and **check their attachments actually open** (download a file and view an image), not
   just that the library lists them. Then drop the scratch database and bucket and delete the drill file (it holds
   secrets).

R2 files are not in the database backups, and they are not immortal: deleted artifacts are purged 7 days after
deletion (archived artifacts after the owner's 30/90-day retention), the content of removed copies 7 days after their
removal, and files no account holds are deleted from the bucket. Keep bucket versioning or replication **at least as long as the database backup retention**, and restore
the bucket version that matches the backup date into the scratch bucket for drills. `rclone sync` mirrors
deletions; keep versions or dated copies ([backups](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/)). See the launch checklist in
[deploy/hosted/README.md](../../deploy/hosted/README.md).

## Status page and support

- Post on `status.mutex.solutions` when users notice: an outage over 5 minutes, failing uploads, slow pages. Say
  what is affected, not the cause; update when it's fixed.
- Support mail goes to `support@mutex.solutions`. We never open anyone's content to answer a question; only a
  report's snapshot, and while it is open the reported copy's text now, is visible to whoever handles that report.
