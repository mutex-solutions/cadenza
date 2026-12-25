# The update check

Once a day a Cadenza server asks the project for the newest version. Two things come of it:

- the server's owner and admins see one quiet line when a newer version is out. Nothing is downloaded or installed;
- the project learns how many servers run and how that number grows. Counting is all it is for. The project promises to
  keep the requests under a hash of a random id only; [a copy goes to PostHog](#what-the-receiver-keeps), an analytics
  service, in the US.

It is **on by default** from v0.3.8, in builds that [have a key](#builds-that-never-ask), and the first request leaves
**after the server's first whole day of running** with that version or a later one. Until then **Admin → Server →
Updates** says when it begins. It is easy to [turn off](#turn-it-off): do it within that day, or [before the first
start](#before-the-first-start), and there is no request at all.

This page tells two things apart. What **your server** does is in this repository, where you can read and test it. What
**the receiver** does with a request is [the project's promise](#what-the-receiver-keeps): its code is not public.

## What is sent

One `GET` request, to `https://updates.mutex.solutions/v1/cadenza/check`:

| Field | Example | What it is |
|---|---|---|
| `method` (query) | `compose` | How the server was installed: `compose`, `homebrew`, `binary` or `unknown` |
| `mode` (query) | `local` | The server's mode: `local` or `public` |
| `X-Client-Session` | `3f2b8c1e-9d47-4a6b-8e21-5c0d7f9a1b34` | The installation id: a random UUID, made once and kept in the server's database. It is not derived from anything of the server |
| `X-Client-Version` | `0.3.8` | The version of the server |
| `X-Request-Time` | `1798000000` | The time of the request, in Unix seconds |
| `X-Request-Id` | 64 hex characters | A random number, new in every request |
| `X-Request-Token` | 64 hex characters | A signature over the id, the time and the random number (HMAC-SHA256, with the key of the release) |
| `User-Agent`, `Accept` | `Cadenza`, `application/json` | Constants |

HTTP itself adds `Host` (the receiver's name) and, on HTTP/1.1, `Connection: close`. There is no body and no cookie, and a
redirect is not followed. A test compares the whole request with this list
(`internal/infrastructure/updatecheck/client_test.go`).

**Never in the request:** the server's address or domain; names; e-mail addresses; titles or content; how many of
anything you have; what anybody does on the server. Like every request on the internet it **comes from** the address of
your server or network, or of the proxy it uses. Cloudflare, which carries it, sees that address; the project [promises
not to store it](#what-the-receiver-keeps).

**Admin → Server → Updates** shows an example with your server's id. The time, the random number and the signature are
new in each request, so it is not a copy of the last one.

## When

- **The first time after a whole day with a switch that works.** The day begins when a server with the check on listens
  for the first time, for a new server and for an update. It is over when the server has been running for 24 hours *and*
  the clock is 24 hours further, whichever takes longer. Time while the server is stopped, can't take its address or has
  lost its database does not count, and setting the clock does not shorten this day. The server counts in steps of 10
  minutes, so a restart can add up to that.
- **The day begins again** when the check is switched from off to on, after a start with the check off, in `log` mode or
  without a key, after a [restore](#backups-and-copies), and in another database. A server that starts with the check off
  stores that before it listens. When its database can't store it, the server does not start, so that no later start takes
  up the old day.
- At the beginning the server makes its id and writes the earliest time of the first request to its log. **Admin →
  Server → Updates** shows the time with the switch, and the **Admin** item of the library's menu names the check once in
  each admin's browser. The install scripts say it too, before the first start that has the check on. Two ways of updating
  from a version before v0.3.8 don't: `./up.sh update` in a Compose folder, and `cadenza-server upgrade`. The day also runs
  while nobody has set up the server yet.
- Then **once every 24 hours**, plus up to 30 minutes at random and up to 10 minutes until the server looks. It is one
  request per database: of several servers on one Postgres database only one runs at a time, and the others wait. After
  the first request the day goes by the server's clock alone: setting the clock can bring the next request forward, also
  after one that failed, or delay it by up to a day.
- A request ends after 10 seconds at the latest. It is written down before it leaves, so when it fails, or the server
  stops during it, the next try is a day later by that clock.
- It never delays the start of the server or a request of a person. Only the switch in the web app waits for it.

The server keeps the id in its database only. It shows it to its admins in **Admin → Server**, and in [`log`
mode](#look-at-the-request-yourself) it writes it to its log. A restart, an update and a new container keep it, and so
does turning the check off and on again, because a new id would count your server twice. A server that is off from its
first start, or has only run in `log` mode, has no id.

### Backups and copies

`cadenza-server restore` keeps the id and the switch as they were in the backup, and ends the schedule: the restored
server waits a whole day of its own. It has the id of the original, so the two count as one. If the backup is from
before you turned the check off, it is on again after the restore: turn it off within that day, or set
`CADENZA_UPDATE_CHECK=off` first.

The server also begins a new day when it finds its database in another place: another SQLite file (its path, its number on the
disk, when it was made), or another Postgres server, database or `settings` table. **It can't tell every copy.** A disk
or a whole Postgres server that was cloned and runs at the same address looks the same, and so does an SQLite file
that was copied over the old one in place. Before you start a server on such a copy, set `CADENZA_UPDATE_CHECK=off`
in its environment; without the variable at a later start, the day begins again.

Importing an account's export brings neither the id nor the switch: the new server has its own.

## Turn it off

Any one of these is enough:

| Where | How |
|---|---|
| Web app | **Admin → Server → Updates** |
| `install-server.sh`, Homebrew | the line `CADENZA_UPDATE_CHECK=off` in the settings file (`~/.config/cadenza-server/env`; with Homebrew `cadenza-server/env` in `$(brew --prefix)/etc`), then restart the service |
| Docker Compose | the line `CADENZA_UPDATE_CHECK=off` in `.env`, then `docker compose up -d --wait` in that folder. A folder from before v0.3.8 needs [one step more](#a-compose-folder-from-before-v038) |
| Anything else | `CADENZA_UPDATE_CHECK=off` in the environment of the server |
| Everywhere | `DO_NOT_TRACK=1` in the same places. It wins over every other setting |

`docker compose restart` is not enough: it starts the old container again, with the old settings.

A value of `CADENZA_UPDATE_CHECK` that the server does not know also means off. When the environment turns the check off,
the web app cannot turn it on. The environment counts for the server that has it: with several servers on one Postgres
database, set it for each, or use the switch, which is kept in the database.

The switch in the web app holds at once. A request leaves only after it is written down in the database, in one step with
a look at the switch. When one is already on its way, from this server or from the one that had the database just before,
the switch waits until it is over, and until then the page does not say off. Once it shows off, no request leaves any more.
If the answer to the switch gets lost, the page shows no switch until the server has said what holds.

### Before the first start

The switch in the web app is enough: nothing leaves in the first day. To have the check off from the start, for a new
server and for one that updates from a version before v0.3.8, give the install script the setting, which it saves:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | CADENZA_UPDATE_CHECK=off sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | CADENZA_UPDATE_CHECK=off sh
CADENZA_UPDATE_CHECK=off ./up.sh    # a new server, with the Compose stacks of v0.3.8 or later
```

The scripts save the choice before the new version is in place. `up.sh` also asks Compose which value the server gets now
and will get with the new version, from every file and variable Compose reads. When off would be lost, it stops before it
pulls or starts anything. Whatever fails before the start, `.env` keeps the version from before, and your choice.

With Homebrew, `docker run -e CADENZA_UPDATE_CHECK=off …` or a server of your own, use the table above before the start.

### A Compose folder from before v0.3.8

**`./up.sh update` in such a folder starts v0.3.8 with the check on, whatever `.env` or the shell says.** So does a new
`CADENZA_VERSION` in `.env` with `docker compose up -d`. Both keep the old stack file, which does not pass the setting
to the server, and the old `up.sh` does not know about it. Nothing is sent in the first day, so the switch in **Admin →
Server** is in time. To turn it off by the setting, update with `install-docker.sh` as above instead: it brings the new
stack files and keeps your data and settings. For a folder other than `~/cadenza`, add `CADENZA_COMPOSE_DIR=<folder>` in
front of `sh`. If you edited the stack file it stays in use. The new `up.sh` then stops before it starts the new version
and says what to add, and `.env` keeps the version from before.

To keep the old files, first put the setting in `compose.override.yml`, then update:

```yaml
services:
  cadenza:
    environment:
      CADENZA_UPDATE_CHECK: "off"
```

Compose reads that file only when `COMPOSE_FILE` in `.env` names it, as in `COMPOSE_FILE=sqlite.yml:compose.override.yml`.
Folders from before v0.3.2 do not. `docker compose config` shows `CADENZA_UPDATE_CHECK` when the server will get it.

If the folder already runs v0.3.8, the switch in the web app works, and so do both ways above.

## Look at the request yourself

- **Admin → Server → Updates** shows an example with your server's id, once it has one.
- `CADENZA_UPDATE_CHECK=log` writes an example to the server's log at each start, as a warning, and sends nothing. It
  makes no id: a server without one shows zeros. `CADENZA_LOG_LEVEL=error` hides it.
- `cadenza-server update-check` prints the version, whether the build has a key (never the key) and an example of the
  request. It needs no database and no network.

## Builds that never ask

The request is signed with a key that only the project's releases hold: the server archives and the
`ghcr.io/mutex-solutions/cadenza` images of a version tag. A release that was built without a key never asks either, and
**Admin → Server → Updates** says so. A build of your own, a fork, a development image and the builds
of a pull request have no key and send nothing. The CLI, the phone apps and the web app never send this request; the web
app shows its state to admins and has the switch. The phone apps have an update check of their
own ([privacy policy](../PRIVACY.md#what-the-apps-handle), App updates).

## What the signature is worth

It makes false installations expensive, not impossible, so the count is an estimate:

- Every release has a key of its own, derived from a master key and the version. The master key is in no release.
- The build stores the key masked with random bytes and spread over the binary, so that a search does not find it. The
  server has to be able to put it together, so somebody who takes the program apart can do it too. That key works for that
  one version, and the receiver can switch it off.
- The receiver, by the project's promise, counts a new id only when it comes back on another day, takes a limited number of new ids an hour, and
  keeps a sudden jump of new ids of one version out of the count until a person has looked at it.

```
key             = HMAC-SHA256(master key, X-Client-Version)                                 32 bytes, one key per version
X-Request-Token = HMAC-SHA256(key, X-Client-Session ":" X-Request-Time ":" X-Request-Id)     in hexadecimal
```

[`testdata/request.json`](../internal/infrastructure/updatecheck/testdata/request.json) holds whole requests with their
keys and signatures, made with a master key for the tests.

## What the receiver keeps

The receiver is a service that the project runs on servers of its own, with one small database. **Its code is not
public**, so nothing here can prove what it does. **This section is the project's promise.** What leaves your server you
can check yourself: the code that sends the request is in this repository.

For each request the receiver checks the form of the fields, the time and the signature, notes the installation in the
rows below, and answers with the newest version. This is all it keeps about installations:

| Kept by the receiver | Content | For how long |
|---|---|---|
| One row per installation | A hash of the id (with a secret of the receiver), first and last time seen, first and current version | Until 90 days after the last request |
| One row per installation and day (at most one in 20 hours) | The same hash, the time, the app (`cadenza`), the channel (`stable`), the version, the version before if it changed, the install method, the mode, whether it was the first request, and whether the version was the newest | 90 days |
| One row per day | How many installations were active and how many were new | For good |
| One row per jump | The day, the version and how many new ids it had | For good |
| One row per hour | How many new ids came | A day or two |

- **A copy goes to PostHog**, an analytics service, in its cloud in the US. The project reads its statistics there. The
  copy is the row per installation and day, sent once the installation was seen on a second day. It goes under the hash,
  which is a pseudonymous id: PostHog can tell that two requests come from one installation, not which one. The receiver
  never sends the id itself or an address, asks PostHog to look up no location, and asks for no profile of a person.
- **The copy at PostHog is kept as long as the project's plan there keeps events** (one year on the free plan), not for
  the 90 days above.
- **Shared.** The service also serves other apps of the project. Each app has its own key, and its rows are kept apart.
- **The receiver stores no address.** Cloudflare, which carries the traffic for the project, sees the address each request comes
  from, as it does for every site it serves. The receiver's code does not read, store or log that address or a location, and
  it writes no log line per request.
- **Backup.** The database is copied to private storage of the project at Cloudflare (R2). A deleted row can be in that
  copy for about 8 days more.
- Only the project can read the numbers. The receiver has no public page with them.

## What the server does with the answer

The answer is treated as text from a stranger: at most 4 KB, a plain `X.Y.Z` version, and exactly the address of that
version under `https://github.com/mutex-solutions/cadenza/releases/`. Anything else is dropped. The server keeps the
version number only, and shows it to its owner and admins while it is newer than its own: in the library's menu and under
**Admin → Server → Updates**.

## When it does not get through

**Admin → Server → Updates** shows the last try and its result, and before the first one when it leaves. A try is
written down before the request leaves, so it does not prove that one arrived; "no answer" is one whose end the server did
not see, because it stopped. The server knows only what came back, so these are possible causes:

- `unreachable`: the server has no way to the internet, the answer took too long or broke off. That is fine; nothing depends on the check. A server behind a proxy
  uses `HTTPS_PROXY` and `NO_PROXY` of its environment. Other calls of the server may read the same two variables, so list
  your S3 storage and other services in your network in `NO_PROXY`.
- `http_401`: the clock of the server is more than an hour off, or the receiver does not know the key of this version.
- `bad_answer`: something answered, but not with what the server takes for a version, such as the sign-in page of a network.
- Any other `http_` with a number: the receiver, or a proxy on the way, had trouble or refused the request.
- `http_409`: the clock went back to before the last request, or another server runs on a copy of this database.
