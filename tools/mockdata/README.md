# Mock data

`tools/mockdata` fills a Cadenza server with a **world**: an owner, members, paired machines, agent
sessions and everything they posted, plus what the owner did with it. It goes through the real API and
the real CLI (the `cadenza` code, run in-process with `--json` output): machines pair with `cadenza
login`, agents post with `cadenza post`, `ask`, `done`, `open` and `share`, and the owner's side is
plain HTTP calls to `/api/v1`. Every screen on web and phone then has realistic content to build and
test against.

## One command

```sh
go run ./tools/mockdata serve                  # the default world
go run ./tools/mockdata serve --world dense    # hundreds of artifacts
go run ./tools/mockdata serve --world empty    # a fresh server, every empty state
```

`serve` starts a throwaway server in this process (temporary data folder, a free port on 127.0.0.1, a
mail sink for members' sign-in codes), seeds it, prints the URL and the owner password, and serves until
Ctrl-C, when the data is deleted.

```
Cadenza mock server  http://127.0.0.1:41541
Owner password       mock-mF2O1v8Ccpj01KSDs4kQ
Seeded               2 machines, 25 artifacts, 7 questions, 3 members
Serving until Ctrl-C.
```

- **Web app**: the server serves the embedded app when it was built (`make web`); otherwise run the dev
  server against it: `cd client/apps/web && CADENZA_API=http://127.0.0.1:41541 pnpm dev`.
- **Android emulator**: `serve --addr 0.0.0.0:18480`, then add `http://10.0.2.2:18480` in the app.
- `--data DIR` keeps the data (reuse it with `cadenza-server`); `--ids FILE` writes the server ids of
  every world key (`a1` → `t_…`, questions, machines, members) and the owner password as JSON, so a test
  can open `/a/<id>` directly.
- Seeding the default world takes about 5 s; dense about a minute.

Seed a server you started yourself:

```sh
go run ./tools/mockdata seed --server http://127.0.0.1:18480 --world default [--password P] [--ids ids.json]
```

A fresh server gets an owner with a new password (printed); an existing one needs `--password` (or
`$CADENZA_OWNER_PASSWORD`). Members sign up with emailed codes, so they need a mail sink: start the
server with `CADENZA_SMTP_URL=smtp://127.0.0.1:2525 CADENZA_SIGNUP=open` and pass `--smtp-listen
127.0.0.1:2525`. Share hosts publish to the same server, which on a loopback address needs
`CADENZA_SHARE_HOSTS_LOOPBACK=1`. What could not be seeded is listed at the end under "Skipped".

Seed a fresh server: posts are new on every run, so seeding twice makes everything twice.

## UI checks

From the repository root, run `make ui` (Go, Node and pnpm). It builds the embedded web app,
installs Playwright's Chromium shell and runs the [screen checks](../../client/e2e/src/ui/screens.spec.ts).
The suite starts a fresh `mockdata serve` for `default` and `empty` on loopback, reads the record IDs
from `--ids`, signs in as the owner and stops both servers afterwards. No running Cadenza instance is needed.

Open `client/e2e/test-results/ui/` for the PNGs, named by width (1280 or 412), theme (light or dark)
and screen. Check sign-in, the library, both versions of `a1`, the answer on `c1`, Share and its existing
link on `a8`, Settings, each Admin section, and the empty library and Clients list. The tests check for
sideways scrolling, text touching the left edge, overlaps, unstyled UI lists and wrapped phone button labels.
The `mock-ui` CI artifact keeps the screenshots for seven days, including on layout failures.

To rerun without rebuilding, from `client/e2e`:

```sh
pnpm exec playwright test -c src/ui                     # both worlds
pnpm exec playwright test -c src/ui -g '412 dark'       # one view
pnpm exec playwright test -c src/ui layout.spec.ts      # layout checks alone, no server
```

### Web interaction budgets

Run `make web-perf` or, after building, `pnpm exec playwright test -c src/perf` in `client/e2e`.
CI runs this check on client changes. One worker seeds `dense` once and opens 100 fresh Chromium
contexts at each width (1280 and 412 px), both at 4× CPU slowdown. This measures web, not native apps.

The browser clock starts at navigation for the first library row, the first keystroke for `header`
(including the search debounce), or the click for the other actions. It stops one animation frame after
the result appears: the filtered row, the artifact body, version 1's replies, the loaded Share destinations
or the CLI list in Settings → Clients. The log shows nearest-rank p50, p95 and p99 in milliseconds.
Either tail above its [budget](../../client/e2e/src/perf/interaction.spec.ts) fails the job.

### Android

For the native app, boot an Android emulator, put `adb` and `maestro` on `PATH` and run from the repository root:

```sh
CADENZA_E2E_WORLD=dense scripts/android-e2e.sh path/to/app.apk
```

This seeds a fresh Local server before the CLI posts its question. Maestro signs in, searches the populated
library, opens the artifact and answers. The CLI checks the reply. Use `dense` or a Local world file without
members, not `default` (Public sign-in). Omit the variable for the usual fast test. The
[full Android flows](../../docs/maintainers/testing-modes.md) use their own seeded Local stack.

## Worlds

| World | Mode | What it shows |
|---|---|---|
| `default` | Public | The design mock (`design/app-web.html`): vm0 and macbook, sessions s1–s5, artifacts a1–a9 with the mock's titles and content, six more templates (r1, b1, c1, d1, p1, fd1), a files post (f1), an archived one (old1), uploads u2–u7 of every kind, canvases u1 (three versions and a draft) and u8, added from a phone and two browsers, open and answered questions, reviews waiting, approved and sent back, access requests, a share host with copies, agents' publish requests, three members (an admin, a member, a suspended one), invites, shares received, a legal report and a blocked sender's report, devices and a notification log |
| `dense` | Local | 342 agent artifacts on five machines and ten sessions (one revoked): every template in every state (working, done, approved, archived), open questions (`q-open-*`, `opt-*`), answered ones by choice and by text, reviews open, approved and sent back, a five-round thread, files posts with every file kind, long titles, Vietnamese, Arabic, Hebrew, Japanese, Chinese, emoji and zero-width spaces, ten uploads, five canvases (eight versions, a long body, RTL, a draft, eight images), seven access requests, grants, mutes, phones waiting to connect |
| `empty` | Local | The owner and nothing else |

Seed any world into Local or Public mode by changing `server.mode` in a copy of it. Two `serve`s give
you two sources (add one to the other's web app under Settings → Sources).

## Adding data

A world is JSON described by [`schema.json`](schema.json) (JSON Schema 2020-12); `"$schema":
"../schema.json"` gives an editor completion and checks. Entries have keys (`a1`, `s3`, `vm0`) that
other entries point at. To add data:

1. Add it to a world in `worlds/` (or write your own file and pass its path to `--world`).
2. `go run ./tools/mockdata validate` checks every world against the schema and its references.
3. `go test ./tools/mockdata` runs the same check and the unit tests.

Useful shortcuts:

- An artifact's round without `data` uses the template's own example, with generated images.
- `"repeat": 40` posts 40 copies; `{n}` in the title is the copy's number, keys become `key-1`, `key-2`, …
- A file is just a name; the seeder generates it from the extension: `png`/`jpg` (gradient,
  `name-1600x1200.png` sets the size), `pdf` (`name-14p.pdf` sets the pages), `csv`, `docx`, `xlsx`,
  `zip`, `html` (a page), `mp4` (a playable 1 s clip), `txt`, `md`, `json`, `log`. In template data,
  `{"file": "shot.png"}` fills an image, video or gallery slot.
- Agents post in order, so the last artifact is on top of the library.
- `ask` on an `options` artifact answers the template's own question instead of asking another one.

## Screen checklist

Every screen, web and phone, and the world and items that fill it. Ids are world keys; `--ids` gives
their server ids.

| Screen | World | Items |
|---|---|---|
| Library: list, groups by client and author | default, dense | all artifacts; dense for long lists, scrolling, paging |
| Library: Needs you | default | a1 (question, waiting), a3 (options), a2, a9 (reviews waiting), access requests, publish requests, share request from Alex |
| Library: Starred | default | a3, u8; dense: `starred-*`, `up-img`, `cv-rules` |
| Library: Archived | default, dense | old1; dense: `*-archived-*`, `up-doc` |
| Library: search, filters (machine, session, Yours, From agents, Public, Agents can read, Approved) | default, dense | vm0/macbook; u1–u8 are yours; a8, u8 public; u3 for all agents; a8 approved |
| Library: unread | default, dense | everything not marked `read` |
| Library: empty states | empty | everything |
| Reading view: ui-change, two rounds, before/after slider, round notes | default | a1 (round 1 has the owner's note) |
| Reading view: test-report, comment | default | a2 (a pinned comment) |
| Reading view: options, open question | default | a3 |
| Reading view: perf-compare, approved review | default | a4 |
| Reading view: data-report (chart, table) | default | a5 |
| Reading view: plan, review sent back | default | a6 |
| Reading view: incident, done | default | a7 |
| Reading view: release-notes, approved | default | a8 |
| Reading view: experiment, review waiting | default | a9 |
| Reading view: research, bug-fix, code-change (answered question), design-review (gallery), progress, feature-demo (video) | default | r1, b1, c1, d1, p1, fd1 |
| Reading view: plain files (csv, html page) | default | f1; dense: `files-mixed-*` (log, json, png, html, mp4, zip), `files-pdf-*` |
| Reading view: many rounds | dense | `rounds` (five rounds, a note on each) |
| Reading view: long titles, unicode, RTL | dense | `long`, `long2`, `u-*` |
| Answered question (by choice / by text) | default, dense | c1; dense `q-answered-*`, `q-free-*` |
| Review: approve / request changes | default | a2, a9 waiting; a4 approved; a6 sent back |
| Uploads: document, spreadsheet, image set, video, web page, other | default | u3 (14-page PDF), u2 (csv), u5 (two photos), u6 (mp4, hidden), u7 (html, unpublished), u4 (docx) |
| Canvas: versions, draft, embedded image and PDF | default | u1 |
| Canvas editor (`/new`, `/a/:id/edit`) | default | u1 has a draft; u8 has none |
| Who can read (per artifact) | default | u4 owner only, u3 all agents, u2 macbook, u1 vm0, u6 hidden; grant on u3 to vm0 |
| Settings → Machines and sessions | default, dense | vm0, macbook; dense has five machines, a revoked session (s10) |
| Settings → Access level, requests, grants, mutes | default, dense | level 2; three requests (one allowed); dense level 1, seven requests, a grant, mutes on pi and s8 |
| Settings → Notifications (kinds, private titles, quiet hours) | default | quiet hours 22:00–07:00 |
| Settings → Notification log | default, dense | two devices (three in dense), test notifications, each tried and failed (the devices are fake) |
| Settings → Devices / phones waiting to connect | dense | three device requests (Local mode) |
| Settings → People (handle, who can send) | default | owner `@long`; Mai always accepted, Sam blocked |
| Settings → Share hosts, public copies, host keys | default | host Home (this server), copies of a8 (kept in sync), u8, fd1 (published by the agent) |
| Settings → Data (retention, export) | default | archived kept 90 days; dense 30 |
| Shared with you, share requests | default | "Onboarding flow v2" from Mai (accepted), "Launch checklist" from Alex (waiting) |
| Shares sent to people | default | a5 sent to @mai |
| Publish requests (agents) | default | a1 to Home (s3, not its own), a5 to @alex |
| Admin: accounts, roles, suspension, invites, admin log | default | Mai (admin), Alex, Sam (suspended); invites to jo@acme.dev and ops@mutex.solutions |
| Admin: reports | default | a copyright report on u8's public copy; Sam's blocked share |
| Sources (several servers) | any two | run `serve` twice and add one to the other |

## Not seeded

- Real times: everything is posted when the seed runs, so the library says "just now"; the order matches.
- Passkeys, SSO and the security log's failures: they need a browser or an identity provider.
- Push that arrives: the devices are web push subscriptions nothing can deliver to, so the log shows
  each try as failed.
- An agent's file whose bytes another session already stored can't be posted (the server answers "not
  uploaded"), so the seeder makes every session's files distinct.
