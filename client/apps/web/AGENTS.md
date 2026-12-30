# apps/web (@cadenza/web)

The web app: React + Vite, installable on phones (PWA, Web Push). The Go
server embeds `dist/` and serves it at `/`.

## Map

- `src/main.tsx`: entry. `src/app/`: the shell, router and routes, services
  (client, stores, file links and uploads) in React context, preferences, the
  action registry and keys. `src/app/test/`: test setup and render helpers.
- `src/features/<feature>/`: one folder per area (library, artifact, settings,
  signin, accounts, links, hosted); screens, their pieces and hooks.
  Code two features share goes into a package (`@cadenza/ui-web` for UI,
  `@cadenza/app-state` for rules), not a shared folder in the app.
- `src/theme/`: fonts, the look, and the generated `tokens.gen.css`.
- `scripts/`: token CSS, icons, copying the viewer build into `dist/`, keeping only WOFF2 fonts, and sending every
  `import()` of the build through `src/app/loadAgain.ts`, as WebKit remembers a file that failed; and the page for keys
  (`keys-page.html`), whose policy (`internal/adapters/webapp/keyspage.go`) runs only files with a hash in it.

## Commands (from `client/`)

```sh
pnpm --filter @cadenza/web dev     # /v1 and /blob go to CADENZA_API or http://localhost:8080
pnpm --filter @cadenza/web test    # Vitest + Testing Library on happy-dom
pnpm --filter @cadenza/web build   # viewer + app + compressed copies
pnpm size                          # bundle budgets (size-budgets.json)
```

## Rules and traps

- Features import each other only through what the app shell needs (routes,
  upload host); share logic through `@cadenza/app-state`, not across features.
- Components never call `fetch`: they use the client and stores from
  `src/app/services.tsx`.
- A canvas is written on `features/artifact/note/`: `NotePage.tsx` around the editor of
  `@cadenza/note-editor`, `noteSession.ts` for saving (text waits in `localStorage` until the server has it; `noteSending.ts` sends what closed pages left).
  `features/artifact/editor/` is the older page with Publish, kept for sources whose server has no notes.
- Heavy screens load on use (canvas editor, viewer chart/diagram); the first
  screen must stay under the bundle budget. Use `lazy` from `src/app/lazy.ts`,
  not React's: it waits while the server is down. A menu that loads late
  is a `LateMenu` (`src/app/`): one button from the start, never a stand-in.
- `test/first-load.test.mjs` holds the first load to what the first screen uses: a new call of that screen goes into
  `startCalls` (`cmd/cadenza-gen/typescript.go`), an icon into `StartIcon`, words of later screens into `S.libraryLater`.
- The library's rows come first: what they don't need waits for `useFirstScreen` (`src/app/firstScreen.ts`), and
  `public/start.js` asks for the list before the app has loaded. `client/e2e/src/ui/library-first-rows.spec.ts` counts it.
- Next come the artifact page's files, then what loads by itself, three parts at a time; a screen somebody opens goes
  before those (`loadAhead`, `loadBehind`). Small files that several later screens share are joined in
  `scripts/joined-files.mjs`: many small files cost a slow phone more than their size.
- `public/start.js` also gets the app's own script and stylesheet again when one is lost, and says so with its own few
  words and inline style (`client/e2e/specs/first-script.spec.ts`). `sw.js` keeps it, so that it runs offline too.
- Wording comes from the design mock; data-dependent wording from
  `@cadenza/app-state`.
