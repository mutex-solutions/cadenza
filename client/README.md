# Cadenza apps

The web app, the Android app, and the code they share. The Go server embeds
the web app build (`apps/web/dist`) and serves it at `/`.

## Layout

| Folder                               | Package                  | What it is                                                                                                                                                                                                                                   |
| ------------------------------------ | ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `packages/app-transport`             | `@cadenza/app-transport` | Plain TypeScript: API client (types in the generated `api.gen.ts` — never edit it, run `go run ./cmd/cadenza-gen`), uploads, sync with the server's change log, offline copy.                                                                |
| `packages/app-state`                 | `@cadenza/app-state`     | Plain TypeScript: the stores and rules both apps share — library filters and rows, sources, settings, links, sign-in, photo to WebP.                                                                                                         |
| `packages/tokens`, `keys`, `strings` | `@cadenza/tokens`, …     | Theme and font tokens, the key registry, user-facing sentences.                                                                                                                                                                              |
| `packages/ui-web`                    | `@cadenza/ui-web`        | Web building blocks (Menu, Dialog, Toast).                                                                                                                                                                                                   |
| `packages/viewer`                    | `@cadenza/viewer`        | Plain TypeScript, no framework: draws posts (templates and files), sandboxes agent webpages, picks spots for pinned comments. Charts and diagrams load only when scrolled into view. Also built as `dist/viewer.js` for the Android WebView. |
| `apps/web`                           | `@cadenza/web`           | React + Vite web app, installable on phones (PWA, Web Push).                                                                                                                                                                                 |
| `apps/mobile`                        | `@cadenza/mobile`        | Expo app. See its README for building with your own EAS project and Firebase.                                                                                                                                                                |

## Commands

Node 24 (`.nvmrc`) and pnpm 12 (`packageManager`).

```sh
pnpm install --frozen-lockfile
pnpm -r typecheck
pnpm -r test
pnpm --filter @cadenza/web build   # builds the viewer and the web app, with .br and .gz copies
pnpm size                          # builds, then checks the bundle budgets
pnpm --filter @cadenza/web dev     # dev server; /v1 and /blob go to http://localhost:8080
```

## Budgets

- Web and phone bundles: the budgets are in `size-budgets.json` (Brotli: 100 KB of JS and
  20 KB of CSS before the library shows, 50 KB per later chunk, 30 KB of JS on public pages;
  the phone's Hermes bundle under 3 MB, the APK under 25 MB). `tools/bundle-size` checks them,
  and on every pull request compares each file with `main`, comments the difference, and fails
  when a group grows over 5 KB without a `size-growth: <why>` line in the PR description. Files
  that were over budget before the check are in `size-baseline.txt`, which only shrinks.
- Android: opens in under 1.5 s; the WebView is created after the first frame.

## Dependencies

Few, pinned to exact versions. `pnpm-workspace.yaml` sets `minimumReleaseAge`, so
nothing newer than 14 days is installed, direct or indirect.
