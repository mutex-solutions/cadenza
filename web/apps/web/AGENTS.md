# apps/web (@cadenza/web)

The web app: React + Vite, installable on phones (PWA, Web Push). The Go
server embeds `dist/` and serves it at `/`.

## Map
- `src/main.tsx`: entry. `src/app/`: the shell, router and routes, services
  (client, stores) in React context, preferences, the action registry and keys.
- `src/features/<feature>/`: one folder per area (library, artifact, settings,
  signin, accounts, links, hosted); screens, their pieces and hooks.
- `src/components/`, `src/pages/`, `src/lib/`: older shared bits not yet in a
  feature or package. Prefer moving code into a feature or `@cadenza/app-state`
  over adding here.
- `src/theme/`: fonts, the look, and the generated `tokens.gen.css`.
- `scripts/`: token CSS, icons, copying the viewer build into `dist/`.

## Commands (from `web/`)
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
- Heavy screens load on use (canvas editor, viewer chart/diagram); the first
  screen must stay under the bundle budget.
- Wording comes from the design mock; data-dependent wording from
  `@cadenza/app-state`.
