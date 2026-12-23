# Roadmap

Where Cadenza is and what is planned next. This is a direction, not a dated promise; follow
[issues](https://github.com/mutex-solutions/cadenza/issues) and the [changelog](CHANGELOG.md) for what has
actually shipped. See the [latest release](https://github.com/mutex-solutions/cadenza/releases/latest) for
binaries. You can run your own server or use [Cadenza Hosted](https://cadenza.mutex.solutions), which we run for you.

## Now: harden v0.3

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
