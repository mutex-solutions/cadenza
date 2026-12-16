# Changelog

Version tags are created from `main` through the release process ([RELEASING.md](RELEASING.md)). Notes for the
current line are in [docs/release-notes/v0.2.md](docs/release-notes/v0.2.md).

## v0.2 — v0.2.4

Everything since v0.1.7, in the v0.2 line (version v0.2.4; the tag is created from `main` by the release process).

### Added

- Access levels, per-artifact rules, Hidden, grants, access requests and review (`cadenza open`, `list`, `--review`)
  (#41, #48).
- New agent command names and the `cadenza setup` skill install, `setup --check` and `setup --plan-check`;
  checksum-verified `cadenza upgrade` (#23, #29, #42).
- Paged library with filters, search, counts, stars and sort groups (#44).
- Owner uploads and canvases with drafts, versions, rename, unpublish and delete (#59 and follow-ups).
- Deletion and retention: deleted artifacts purged after 7 days, archived retention at 30 or 90 days (#64).
- A new web app: full-page library, sidebar, Terminal themes, keyboard and screen-reader support, `/a/<id>` links
  with `/t/<id>` redirects (#54, #57, #60, #68).
- Local mode device approval from a trusted device or `cadenza-server device` (#62).
- Public mode: accounts and roles, invites, quotas, SMTP email, per-account export and import (#63).
- Sign-in: passkeys, email links with verified addresses, recovery codes, company SSO through OpenID Connect,
  signed-in devices, security log and rotating app refresh tokens (#68, #120).
- Share hosts, host keys, public copies at `/p/`, sending to people with consent at `/s/`, share invites,
  contacts, blocks and agent `hosts` / `share` commands (#80).
- Signed `.cadenza` files: export and read-only open in the app and with `cadenza-server export` / `open` (#66).
- Notification settings, quiet hours, private titles, badge counts, UnifiedPush and the push relay for the
  official phone apps; the relay service lives in `web/services/relay` (#78, #79).
- iOS and Android phone apps from one codebase: multiple servers, shared viewer, answers with photos, links,
  device approval, sharing and relay notifications (#53, #60, #101).
- Operations: `cadenza-server backup` / `restore` on SQLite and Postgres, `/healthz`, `/metrics`, request logs
  with request ids, JSON logs (#42).
- Hosted deployment shape and workflow: split web/API hosts, preflight, API then web deploy, rollback by tag, and
  legal/report/counter-notice pages (#57, #112).
- Report and counter-notice forms at `/report` and `/report/counter`; terms acceptance at first-run setup (#57).

### Changed

- Reading follows the access level; file links are signed per readable thread and live 5 minutes; writing stays
  with the holding session with takeover after 10 idle minutes (#41).
- SQLite load tuning: one queued writer, read pool, background checkpoints and written limits (#39).
- One server per database; a second server refuses to start (#32).
- Layered server architecture with wire wiring; TypeScript workspace split into `app-transport` and `app-state`
  (#69, #72, #73, #77).
- Bundled Geist Mono on the phone app; monospace stacks use system fonts (#73).
- CI selects only the areas a change touches; bundle budgets, server benchmarks and three-mode test stacks
  (#25, #28, #30, #34, #75).
- Release tags are verified against `main` and green CI before building; Android releases attach only to an
  existing release; hosted deploys run through the `hosted` environment (#112).

### Fixed

- Security and correctness fixes across review rounds: owner/admin guards, SSO leaver checks and session caps,
  upload proof before a file becomes an account's, email verification before shares route to an address, owner
  queries and per-account signing keys, SSRF guards for Web Push, UnifiedPush, SSO and share hosts, per-account
  notification queues with per-send timeouts, split-origin CSRF, pairing-code rate limits, stream sign-in
  re-checks, import memory and quota limits, publish and import races, Postgres writer lock loss (#80, #82, #86,
  #106, #107, #108, #109, #110, #114, #115, #116, #118, #119, #121, #123).
- Test and flakiness fixes across Go, web and phone flows; mobile Maestro flows for the test guide (#101, #105,
  #111, #128).

### Known limits

- Account invite sign-up acceptance is not wired in the web app; add accounts through company SSO.
- Account deletion is not implemented in the app yet.
- Setting an account email and per-account quotas are API calls; server defaults are environment variables.
- The server container image is `linux/amd64` only; the server binary covers linux/darwin amd64/arm64.
- Phone apps are tested on the Android emulator only; iOS builds for the simulator.
- Release artefacts are checksum-verified but not signed (#43).
