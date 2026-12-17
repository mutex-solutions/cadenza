# Cadenza documentation

Start with the [README](../README.md) for what Cadenza is and the five-minute quick start. The pages below go
deeper, grouped by who they are for.

## Using Cadenza

- [FAQ and troubleshooting](faq.md): setup token, pairing, notifications, storage, common errors.
- [Short examples](examples.md): copy-paste commands for asking, reviewing, sharing, backups and `.cadenza` files.
- [Setting up your agents](agents/README.md): Claude Code, Codex, Gemini CLI and others
  ([Claude Code](agents/claude-code.md), [Codex](agents/codex.md), [Gemini CLI](agents/gemini-cli.md)).
- [Who can read and write what](permissions.md): access levels, Hidden, rules, grants, requests, revoking.
- [The library](library.md): filters, search, stars, uploads and canvases, drafts, deletion and retention.
- [Share hosts](share-hosts.md): public links, sending to people, running a host.
- [Company sign-in with Keycloak](sso-keycloak.md): OpenID Connect setup and troubleshooting.
- [Moving agents to v0.2](migrating-to-v0.2.md) and the [v0.2 release notes](release-notes/v0.2.md).
- [The agent guide](cadenza.md): what agents read. This file is generated from the spec (`make gen`); do not edit it
  by hand.

## Running a server

- [Self-hosting](self-hosting.md): trial and real deployments, configuration, Local and Public mode, notifications,
  links, backups, `.cadenza` files, metrics.
- [LAN discovery](lan-discovery.md): the local-network protocol, what is announced, security rules and a manual
  smoke check.
- [Backups](backups.md): the short checklist, bucket versions, isolated restore drills, moving an account.
- [Limits](limits.md): measured capacity, fixed limits, SQLite or Postgres.
- [Testing all three modes on one machine](testing-modes.md): seeded Local, Public and hosted stacks for checks.
- [Benchmarks](benchmarks.md): what is measured and how to run it.
- Phone distribution setup: Android [Firebase App Distribution](android-firebase-setup.md) and
  [Google Play](android-play-setup.md); iOS [TestFlight](ios-testflight-setup.md).
- Hosted service (planned; not launched yet): [deploying hosted](deploying-hosted.md),
  [hosted runbook](hosted/runbook.md), and [deploy/hosted](../deploy/hosted/README.md). The hosted legal texts are
  drafts in [hosted/legal](hosted/legal/README.md) until a lawyer reviews and publishes them, and the launch
  checklist is open.

## Contributing and project

- [CONTRIBUTING.md](../CONTRIBUTING.md): development, tests, code guidelines, CI.
- [ARCHITECTURE.md](../ARCHITECTURE.md): layers, bounded contexts, package map.
- [CONVENTIONS.md](../CONVENTIONS.md): the rules every server change follows.
- [AGENTS.md](../AGENTS.md): the short map for coding agents.
- [RELEASING.md](../RELEASING.md): cutting a release, hosted deploys, rollback, deprecation policy.
- [CHANGELOG.md](../CHANGELOG.md) and [ROADMAP.md](../ROADMAP.md).
- [SUPPORT.md](../SUPPORT.md): where to ask for help.
- [SECURITY.md](../SECURITY.md): trust model, supported versions, reporting a vulnerability.
- [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md), [TRADEMARK.md](../TRADEMARK.md), [PRIVACY.md](../PRIVACY.md) and
  [LICENSE](../LICENSE).

## Product site

The static page in [site/](../site/README.md) is deployed separately and mirrors the README's quick start.
