# The update check

Once a day a Cadenza server asks the project for the newest version. Two things come of it:

- the server's owner and admins see one quiet line when a newer version is out. Nothing is downloaded or installed;
- the project learns how many servers run and how that number grows. Counting is all it is for. The project keeps the
  requests under a hash of a random id, and [a copy goes to PostHog](#what-the-receiver-keeps), an analytics service, in the US.

It is **on by default** from v0.3.7, and the first request leaves **a day after the server first starts** with that
version or a later one. Until then **Admin → Server → Updates** says when it begins. It is easy to [turn
off](#turn-it-off): do it within that day, or [before the first start](#before-the-first-start), and there is no request
at all.

## What is sent

One `GET` request, to `https://updates.mutex.solutions/v1/cadenza/check`:

| Field | Example | What it is |
|---|---|---|
| `method` (query) | `compose` | How the server was installed: `compose`, `homebrew`, `binary` or `unknown` |
| `mode` (query) | `local` | The server's mode: `local` or `public` |
| `X-Client-Session` | `3f2b8c1e-9d47-4a6b-8e21-5c0d7f9a1b34` | The installation id: a random UUID, made once and kept in the server's database. It is not derived from anything of the server |
| `X-Client-Version` | `0.3.7` | The version of the server |
| `X-Request-Time` | `1798000000` | The time of the request, in Unix seconds |
| `X-Request-Id` | 64 hex characters | A random number, new in every request |
| `X-Request-Token` | 64 hex characters | A signature over the id, the time and the random number (HMAC-SHA256, with the key of the release) |
| `User-Agent`, `Accept` | `Cadenza`, `application/json` | Constants |

HTTP itself adds `Host` (the receiver's name) and, on HTTP/1.1, `Connection: close`. There is no body and no cookie, and a
redirect is not followed. A test compares the whole request with this list
(`internal/infrastructure/updatecheck/client_test.go`).

**Never in the request:** the server's address or domain; names; e-mail addresses; titles or content; how many of
anything you have; what anybody does on the server. Like every request on the internet it **comes from** the address of
your server or network. Cloudflare, which carries it, sees that address; the project [does not store
it](#what-the-receiver-keeps).

**Admin → Server → Updates** shows the request of your server, id included.

## When

- **The first time a day after the first start** of v0.3.7 or later, by the server's clock. That holds for a new server and
  for an update, however it was installed, so whoever runs it can turn the check off before anything is sent. The server
  makes its id at that start and writes the time of the first request to its log. **Admin → Server → Updates** shows the
  time with the switch, and the **Admin** item of the library's menu names the check once in each admin's browser. The
  install scripts say it too, before they start a server that had no update check yet.
- Then **once every 24 hours**, plus up to 30 minutes at random and up to 10 minutes until the server looks. It is one
  request per database: of several servers on one Postgres database only one runs at a time, and the others wait.
- A request ends after 10 seconds at the latest. When it fails there is no retry before the next day.
- It never delays the start of the server or a request of a person. Only the switch in the web app waits for it.

The server keeps the id in its database only. It shows it to its admins in **Admin → Server**, and in [`log`
mode](#look-at-the-request-yourself) it writes it to its log. A restart, an update and a new container keep it, and so
does turning the check off and on again, because a new id would count your server twice. A restored backup has the id of
the original, and the two count as one. A server that is off from its first start has no id.

## Turn it off

Any one of these is enough:

| Where | How |
|---|---|
| Web app | **Admin → Server → Updates** |
| `install-server.sh`, Homebrew | the line `CADENZA_UPDATE_CHECK=off` in the settings file (`~/.config/cadenza-server/env`; with Homebrew `cadenza-server/env` in `$(brew --prefix)/etc`), then restart the service |
| Docker Compose | the line `CADENZA_UPDATE_CHECK=off` in `.env`, then `docker compose up -d --wait` in that folder. A folder from before v0.3.7 needs [one step more](#a-compose-folder-from-before-v037) |
| Anything else | `CADENZA_UPDATE_CHECK=off` in the environment of the server |
| Everywhere | `DO_NOT_TRACK=1` in the same places. It wins over every other setting |

`docker compose restart` is not enough: it starts the old container again, with the old settings.

A value of `CADENZA_UPDATE_CHECK` that the server does not know also means off. When the environment turns the check off,
the web app cannot turn it on. The switch in the web app holds at once: when a request is already on its way, the switch
waits for its end, and once it shows off no request leaves any more.

### Before the first start

The switch in the web app is enough: nothing leaves in the first day. To have the check off from the start, for a new
server and for one that updates from a version before v0.3.7, give the install script the setting, which it saves:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | CADENZA_UPDATE_CHECK=off sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | CADENZA_UPDATE_CHECK=off sh
CADENZA_UPDATE_CHECK=off ./up.sh    # a new server, with the Compose stacks of v0.3.7 or later
```

With Homebrew, `docker run -e CADENZA_UPDATE_CHECK=off …` or a server of your own, use the table above before the start.

### A Compose folder from before v0.3.7

**`./up.sh update` in such a folder starts v0.3.7 with the check on, whatever `.env` or the shell says.** So does a new
`CADENZA_VERSION` in `.env` with `docker compose up -d`. Both keep the old stack file, which does not pass the setting
to the server, and the old `up.sh` does not know about it. Nothing is sent for a day, so the switch in **Admin →
Server** is in time. To turn it off by the setting, update with `install-docker.sh` as above instead: it brings the new
stack files and keeps your data and settings. For a folder other than `~/cadenza`, add `CADENZA_COMPOSE_DIR=<folder>` in
front of `sh`. If you edited the stack file it stays in use, and the new `up.sh` stops before it starts the new version
and says what to add.

To keep the old files, first put the setting in `compose.override.yml`, then update:

```yaml
services:
  cadenza:
    environment:
      CADENZA_UPDATE_CHECK: "off"
```

Compose reads that file only when `COMPOSE_FILE` in `.env` names it, as in `COMPOSE_FILE=sqlite.yml:compose.override.yml`.
Folders from before v0.3.2 do not. `docker compose config` shows `CADENZA_UPDATE_CHECK` when the server will get it.

If the folder already runs v0.3.7, the switch in the web app works, and so do both ways above.

## Look at the request yourself

- **Admin → Server → Updates** shows the request of your server.
- `CADENZA_UPDATE_CHECK=log` writes it to the server's log at each start, and sends nothing.
- `cadenza-server update-check` prints the version, whether the build has a key (never the key) and an example of the
  request. It needs no database and no network.

## Builds that never ask

The request is signed with a key that only the project's releases hold: the server archives and the
`ghcr.io/mutex-solutions/cadenza` images of a version tag. A build of your own, a fork, a development image and the builds
of a pull request have no key and send nothing. The CLI, the phone apps and the web app have no part in it.

## What the signature is worth

It makes false installations expensive, not impossible, so the count is an estimate:

- Every release has a key of its own, derived from a master key and the version. The master key is in no release.
- The build stores the key masked with random bytes and spread over the binary, so that a search does not find it. The
  server has to be able to put it together, so somebody who takes the program apart can do it too. That key works for that
  one version, and the receiver can switch it off.
- The receiver counts a new id only when it comes back on another day, takes a limited number of new ids an hour, and
  keeps a sudden jump of new ids of one version out of the count until a person has looked at it.

```
key             = HMAC-SHA256(master key, X-Client-Version)                                 32 bytes, one key per version
X-Request-Token = HMAC-SHA256(key, X-Client-Session ":" X-Request-Time ":" X-Request-Id)     in hexadecimal
```

[`testdata/request.json`](../internal/infrastructure/updatecheck/testdata/request.json) holds whole requests with their
keys and signatures, made with a master key for the tests.

## What the receiver keeps

The receiver is a service that the project runs on servers of its own, with one small database. **Its code is not
public.** This page is the project's promise of what it does. What leaves your server you can check yourself: the code that
sends the request is in this repository.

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
- **No address is stored.** Cloudflare, which carries the traffic for the project, sees the address each request comes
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

**Admin → Server → Updates** shows the last request and its result, and before the first one when it leaves.

- `unreachable`: the server has no way to the internet. That is fine; nothing depends on the check. A server behind a proxy
  uses `HTTPS_PROXY` and `NO_PROXY` of its environment. Other calls of the server may read the same two variables, so list
  your S3 storage and other services in your network in `NO_PROXY`.
- `http_401`: the clock of the server is more than an hour off.
- `http_409`: the clock went back to before the last request, or another server runs on a copy of this database.
