# Testing all three modes on one machine

`scripts/modes/` starts Cadenza in each of its three shapes, seeds it with realistic data through the real CLI and
API, and runs CLI, API, browser and phone checks against it. Use it before a release, or to try a change the way
people will run it. Needs Linux or macOS with Go, Node and pnpm (as for `make web build`), Docker, python3 and curl.

| Mode | Command | What runs |
|---|---|---|
| Local | `scripts/modes/local.sh` | `bin/cadenza-server` in Local mode on SQLite, the web app embedded, port 18480 |
| Self-hosted Public | `scripts/modes/public.sh` | `bin/cadenza-server` in Public mode on Postgres, with Keycloak (company SSO) and Mailpit (email) in Docker, port 18490 |
| Hosted rehearsal | `scripts/modes/hosted.sh` | [`deploy/local-hosted`](../../deploy/local-hosted/README.md): web app and API on two HTTPS hosts, Postgres, terms set, port 9443 |

Each script builds what it needs (`make web build`, or the Docker images for hosted; `CADENZA_MODES_PREBUILT=1`
reuses `bin/`), starts the stack, seeds it and prints the addresses. It never prints a secret: passwords and tokens
go to the stack's `credentials.env` (mode 600), whose path it prints.

```sh
scripts/modes/local.sh            # build, start, seed
scripts/modes/smoke.sh local      # CLI and API flows, PASS/FAIL per step
scripts/modes/e2e.sh local        # Playwright: the smoke spec and the Local-only specs
scripts/modes/android.sh app.apk  # the phone app's Maestro flows on the Pixel 6a emulator (Local only)
scripts/modes/local.sh down       # stop, keep the data;  `start` starts it again
scripts/modes/local.sh clean      # stop and delete everything
```

The same goes for `public` and `hosted`. The three can run at once; their ports do not overlap.

## What the seed holds

The mock's scenario (`client/e2e/src/scenario.ts`), made the way people make it:

- the owner, set up on first run (hosted: accepting the terms);
- two machines, `vm0` and `macbook`, paired with the real `cadenza login` and approved by the owner;
- their agent sessions' posts, questions (one waiting), finished threads and read requests;
- the owner's uploads and notes;
- a share: one artifact exported as a signed `.cadenza` file.

Public mode adds: the owner's email `owner@acme.dev`, company SSO through the Keycloak realm `cadenza`
(`deploy/test-modes/public/realm-cadenza.json`), a second account (`bob@acme.dev`, signed in through Keycloak), and
an invite to `carol@acme.dev`, which lands in Mailpit at <http://localhost:18494>.

## State

Everything lives under `~/.cache/cadenza-build/modes/<mode>/` (`CADENZA_MODES_DIR` moves it):

| File | What |
|---|---|
| `credentials.env` | Owner password and session token; Public: Bob's token and the Keycloak test passwords |
| `stack.json` | The seeded ids (threads, questions, own artifacts), no secrets |
| `api_url`, `web_url` | Where the API and the web app are |
| `legal.json` | Hosted: expected terms version and addresses from the resolved Compose settings. If missing on a kept stack, run `scripts/modes/hosted.sh start`. |
| `server.log`, `data/` | The server's log and data (Local and Public; hosted: `docker compose logs`) |
| `machines/<name>/` | Each paired machine's CLI config: run the CLI as it with `CADENZA_CONFIG_DIR` |
| `caddy-root.crt`, `ca-bundle.crt` | Hosted: Caddy's local CA, and the system bundle plus it (for `SSL_CERT_FILE`) |
| `smoke/<time>/` | Each smoke run: its machine, outputs and log |

Nothing is added to your system's trust store for hosted: the scripts hand the CA to curl (`--cacert`), Node
(`NODE_EXTRA_CA_CERTS`) and the CLI (`SSL_CERT_FILE`), and Playwright ignores certificate errors in this mode. To
use the hosted stack in your own browser, trust the CA as [deploy/local-hosted](../../deploy/local-hosted/README.md)
explains.

## Smoke flows

`scripts/modes/smoke.sh <mode>` pairs a new machine each run, then checks, printing PASS or FAIL per step:

1. the server is healthy;
2. pairing (`cadenza login`, the owner approves the code);
3. posting a filled template;
4. asking a question; the owner answers through the API and `cadenza wait` receives it;
5. `cadenza list` at the access level;
6. `cadenza open` on the owner's notes asks (exit 2); the owner allows the request; `open` then prints it;
7. posting an image and reading it back (the saved file matches the stored hash);
8. the owner deletes it; `open` then fails;
9. `cadenza-server backup`, then `restore` into a fresh database (a new SQLite file, or a new Postgres database), so
   the running stack is untouched.

## Playwright against a mode

`scripts/modes/e2e.sh <mode> [playwright args]` sets `CADENZA_E2E_MODE` and `CADENZA_E2E_STACK` and runs
`client/e2e` against the running stack instead of a server per worker: `specs/smoke.spec.ts` and
`specs/modes/<mode>.spec.ts`, one worker, no build. Without `CADENZA_E2E_MODE` the suite runs as before and skips
`specs/modes/`.

| Mode | Specs |
|---|---|
| Local | A new browser asks to connect; the owner approves its code in Settings; it then sees the library |
| Public | Company SSO: Bob signs in through the Keycloak login page. Email: the owner asks for a code, the test reads the email from Mailpit and signs in once with its link and once with its code. Passkey: the owner adds one in Settings with Chromium's virtual authenticator, then signs in with it in a fresh browser (the passkey is removed afterwards) |
| Hosted | The terms the server publishes and the owner accepted at setup; the web host reads through the API host; the public report form (see below) |

The report form is sent from the web host to the API host: the API's origin check (`httpapi.checkOrigin`) accepts
`CADENZA_WEB_URL`'s origin and `CADENZA_CORS_ORIGINS` as well as its own
([#74](https://github.com/mutex-solutions/cadenza/issues/74)).

The terms checkbox itself shows only on a server's first run; the hosted script accepts the terms through that same
setup call, and the web app's unit tests cover the checkbox.

## Several agents and devices at once

`scripts/e2e-together.sh [playwright args]` runs `client/e2e/src/together`: every case has a server of its own, two
paired computers with an agent each (the real CLI), and two browsers of the owner, each signed in for itself. Each
case runs on SQLite and on Postgres. The script starts Postgres in a container that is gone at the end, and fetches
the CLIs of v0.3.1 and v0.3.3 and the server of v0.3.8 (for its web app) once, checked against the sums in it. It runs
nightly on main (`.github/workflows/e2e-together.yml`; a failure opens an issue) and before a new minor (RELEASING.md).

```sh
scripts/e2e-together.sh                                          # everything, about a minute after the build
scripts/e2e-together.sh --project=sqlite two-posts               # one file, on SQLite
CADENZA_E2E_PREBUILT=1 scripts/e2e-together.sh --repeat-each 10  # look for races, with bin/ as it is
```

- `cadenza.server.outage(during, signal)` stops the server (`SIGTERM`) or kills it (`SIGKILL`), runs `during` while
  nothing listens, and starts it again on the same port and data.
- The `share-*` cases use the fixture of `people.ts`: Long and Mai, two accounts on one Public server, each with a
  browser and an agent, and a second server as share host where a case asks for one.
- On a busy disk a server can take over 15 seconds to start: `CADENZA_E2E_TMP=/tmp/together` keeps the data in memory
  where `/tmp` is a tmpfs.
- Nothing is retried: a case that fails one time in ten has found a race, in the product or in the case.
- Cases for a part that is not built yet are written with `scenario("<part>", …)` and listed as skipped. The change
  that brings the part adds it to the list in `next.ts`; a server that names the part in its `features` without
  that fails `waiting.spec.ts`. `CADENZA_E2E_JOINED=editing` runs them on another build.

## The upgrade of a used server

`scripts/upgrade-rehearsal.sh <commit>` fills the released server, replaces it with the commit's and compares what
everybody sees, on SQLite and on Postgres. It also kills the server inside each migration and tries the way back.
[tools/rehearsal](../../tools/rehearsal/README.md) says what it tries and what to do with a difference.

## The phone

`scripts/modes/android.sh [app.apk] [flow ...]` runs the Maestro flows in `client/apps/mobile/e2e` against the Local
stack, one per phone case of the test guide: sign-in (password, Local mode device approval, the browser's "Sign in the
app?" consent before a `cadenza://` hand-off), the library (filters, search, star, pull to check), an artifact (read,
approve and undo, ask for changes, access requests, answer a question), a file shared into the app from Android's Files
app, long-press, swipe back, quick swipes across a row of pictures, Settings (clients, notifications, text size, theme), a second source, sign out and remove,
and the Fold's two panes. It boots the `pixel6a` AVD headless through `sg kvm`, installs the APK, has `vm0` and
`macbook` post, ask and ask to read through the real CLI, starts a second empty Local server for "add a source" (port +
1, `CADENZA_MODES_SECOND_PORT`), and for the flows that make accounts (`sign-up-*`, `accept-first`, `share-first`) a
Public server with open sign-up whose emailed codes `scripts/modes/mail-codes.py` catches (port + 2 to + 4,
`CADENZA_MODES_PEOPLE_PORT`), runs each flow and prints `PASS` or `FAIL` per flow, with its log and screenshots
under `<modes dir>/android/<flow>/`. Name flows to run only those (`scripts/modes/android.sh app.apk swipe-back
fold-two-pane`); flows tagged `known-issue` (an app gap with an open issue) run only when named. `fold-*` flows run
with the screen at 1768x2208, 320 dpi (884 dp, the Fold's inner screen) and reset it afterwards. `answer-question` also
checks the agent's `cadenza wait` gets the answer. Without an APK it builds a release one for x86_64 the way CI does (a
debug APK loads its JavaScript from Metro, so it does not run on its own). Maestro 2.12.0, CI's version, is downloaded
into the cache folder if it is not on `PATH`. `CADENZA_AVD` picks another AVD; `ANDROID_HOME` the SDK. The flows clear
the app's and Chrome's data, so the script touches only the emulator that runs that AVD, or the emulator
`ANDROID_SERIAL` names, whatever else is connected.

## Ports

The Public stack listens on 127.0.0.1 only. The Local server listens on all interfaces so the emulator reaches it
at `10.0.2.2`, so it is reachable from your network while it runs, with test data and a random owner password. The
hosted Caddy publishes its port as `deploy/local-hosted` does, on 127.0.0.1 only.

| Port | What |
|---|---|
| 18480 | Local server (`CADENZA_MODES_LOCAL_PORT`) |
| 18481 to 18484 | `android.sh`: the second server, the Public one with open sign-up, and the mail it sends |
| 18490 | Public server (fixed: the Keycloak client's redirect URI names it) |
| 15490 | Public Postgres |
| 18491, 18492 | Keycloak, and its health port |
| 18493, 18494 | Mailpit SMTP, and its web page and API |
| 9443 | Hosted HTTPS (`CADENZA_MODES_HOSTED_PORT`) |
