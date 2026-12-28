# @cadenza/app-transport

How the apps talk to a Cadenza server. Plain TypeScript, no DOM, no React,
no other workspace package.

## Map

- `src/api.gen.ts`: request and response types and the addresses of the calls
  the web app's first screen makes, generated from `internal/spec`. Entry
  `@cadenza/app-transport/api`. `src/api.later.gen.ts` holds the other
  addresses (entry `/laterApi`), so that they stay out of its first load.
- `src/everyCall.ts`: `createClient` as everybody but the web app uses it, with
  every call. The web app takes `/startClient` and adds the rest with its first
  later file (`addEndpoints`).
- `src/client.ts`: `createClient`, the typed `call(name, …)`, `ApiError`, CSRF.
- `src/upload.ts`: hashing and uploading files before a reply or artifact.
- `src/sync/`: `SyncEngine` follows the server's change log (live stream in
  `eventStream.ts`, polling over `eventLog.ts`) and keeps an offline copy
  (`savedCopy.ts`) through `src/storage.ts`. `test/fakeEventSource.ts` is
  its scriptable EventSource.
- `src/test/fakes.ts`: `fakeFetch` and API fixtures; other workspaces' tests
  import it as `@cadenza/app-transport/test/fakes`.

## Commands

```sh
pnpm --filter @cadenza/app-transport test
pnpm --filter @cadenza/app-transport typecheck
```

## Traps

- Never edit `api.gen.ts` or `api.later.gen.ts`. Change the spec, then `make gen` (or
  `go run ./cmd/cadenza-gen`) from the repository root.
- New endpoints need nothing here: `call` is typed from the endpoint table. One
  that the web app's first screen calls also goes into `startCalls`
  (`cmd/cadenza-gen/typescript.go`).
- Anything that is a rule about the data (wording, filters, grouping) belongs
  in `@cadenza/app-state`, not here.
