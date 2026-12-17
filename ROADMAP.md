# Roadmap

Where Cadenza is and what is planned next. This is a direction, not a dated promise; follow
[issues](https://github.com/mutex-solutions/cadenza/issues) and the [changelog](CHANGELOG.md) for what has
actually shipped. The latest release tag is v0.1.7. The v0.2 line (version v0.2.4) is an unreleased pre-release in
development on `main`; its [release notes](docs/release-notes/v0.2.md) list what is in it and its known limits, and
the hosted service at cadenza.mutex.solutions is not launched.

## Now: finish and harden v0.2

- **Public mode and hosted readiness**: close the gaps listed under known limits in the v0.2 notes — the account
  invite sign-up page, account deletion and data erasure, editing an account's email and quotas from the web app —
  and finish the operator checklist before any hosted launch (legal review and publication, marked DMCA agent,
  monitoring and support).
- **Security and correctness**: keep acting on external review findings; see [SECURITY.md](SECURITY.md) for the
  supported version and reporting process.
- **Docs and examples**: keep the quick start, Public mode walkthrough and troubleshooting current with the code.

## Next

- **Releases**: signed release artefacts (issue #43), a multi-architecture server container image (arm64 as well
  as amd64), and stable-only Homebrew updates if prereleases should not move the tap.
- **Phone apps**: real-device testing for Android and iOS, TestFlight and App Store distribution for iOS; keep the
  Android emulator and iOS simulator checks green on every change.
- **Scale**: benchmark and document many-account Public servers and share hosts; keep the measured limits in
  [the limits page](https://mutex.solutions/docs/cadenza/reference/limits/) current.
- **Sharing and team features**: richer people and sharing management, and admin views for quotas and account data,
  as they are designed and reviewed.

## Later

- More first-class agent integrations beyond the `cadenza` command and MCP, as agent environments change.
- Additional storage and database options if they can be supported and tested without weakening the single-server
  model.

## Not planned

- Cadenza does not act as an agent or write code; it is the place agents show their work and ask you.
- Content is not end-to-end encrypted: whoever operates a server can read what is stored there. Hosted operators
  should say so to their users.
