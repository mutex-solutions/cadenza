# client/: the TypeScript workspace

Adds to the repository's root `AGENTS.md`. pnpm workspace: two apps, the
packages they share, the bundle-size tool and the Playwright suite. Humans
start at `README.md`.

## Map

| Folder                               | What it is                                                                           |
| ------------------------------------ | ------------------------------------------------------------------------------------ |
| `packages/app-transport`             | Talking to a server: typed client, generated API types (`/api` entry), uploads, sync |
| `packages/app-state`                 | Stores and rules both apps share (library, sources, settings, links, sign-in)        |
| `packages/tokens`, `keys`, `strings` | Theme tokens, key registry, user-facing sentences                                    |
| `packages/ui-web`                    | Web building blocks (Menu, Dialog, Toast)                                            |
| `packages/note-editor`               | The canvas editor (CodeMirror 6): loaded on use on the web, one file on the phone    |
| `packages/viewer`                    | Renders artifacts; also built as `viewer.js` for the phone's WebView                 |
| `apps/web`, `apps/mobile`            | The web app (React + Vite) and the phone app (Expo)                                  |
| `tools/bundle-size`                  | Compresses the web build, checks bundle budgets                                      |
| `tools/note-storm`                   | Random runs of a browser, a phone and an agent on one canvas, for lost words         |
| `e2e`                                | Playwright flows against a real server                                               |

Each package and app has its own `AGENTS.md` with local details.

## Commands (run here)

```sh
pnpm install --frozen-lockfile
pnpm -r typecheck
pnpm -r test          # flaky "ENOTEMPTY .vitest-cache" under load: rerun
pnpm lint             # ESLint, import boundaries, knip (dead code), duplicates, Prettier
pnpm format <files>   # Prettier --write
```

## Boundaries (checked by `pnpm lint`)

- `.dependency-cruiser.cjs`: packages never import apps; apps never import
  each other; import a package by name (or an `exports` entry), never its
  `src/`; `app-transport` and `app-state` have no React or DOM.
- `knip.ts`: unused files, exports and dependencies fail, in default and
  production mode. An export used only by its unit test is tagged
  `/** @internal Exported for its tests. */`; anything else unused is deleted.
- `.jscpd.json`: no duplicated block of 15+ lines. Shared logic goes up into
  `app-state` as a pure function with a test, not copied between apps.

## Conventions

- One component per file, test next to it (`Thing.tsx`, `Thing.test.tsx`).
- Barrels only at a package's `src/index.ts` (and `app-state`'s `src/web.ts`, for what the phone must not carry),
  with named re-exports, never `export *`. Inside a package or feature, import the file directly.
- A short leading comment says what a module is for; inline comments only for
  a non-obvious why. No `utils`/`helpers`/`common` files.
- An error for a person is a `PlainError` (what couldn't be done, and what to do) and is shown with `errorLine` or
  `ErrorText`. Work of the phone or the browser goes through `orSay`. The raw text of any other error goes to the log.

## Traps

- Generated, never edit: `packages/app-transport/src/api.gen.ts` and `api.later.gen.ts` (`make gen`
  from the repo root) and `apps/web/src/theme/tokens.gen.css`
  (`pnpm --filter @cadenza/web gen:tokens`).
- `pnpm-workspace.yaml` refuses packages younger than 14 days; pin exact versions.
