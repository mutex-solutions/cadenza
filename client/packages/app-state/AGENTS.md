# @cadenza/app-state

What the web and phone apps share beyond transport: the stores that hold
cross-feature state and the plain rules both apps follow. Plain TypeScript,
no DOM, no React; imports only `@cadenza/app-transport`.

## Map

- `src/library/`: filters, sections and rows, row wording and status, the
  one-server `LibraryStore` and the many-sources `SourcesLibraryStore`.
- `src/settings/`: access levels, machines and sessions, permissions,
  `SettingsStore`.
- `src/artifact/`: artifact heading, cards, access wording, canvas drafts, attached files, markdown editing
  and preview, upload checks. A canvas that saves itself: `noteMerge.ts` (two texts merged by line),
  `noteHold.ts` (saving against the server, merging when it refuses; its first comment is the rule no word is lost by,
  and `tools/note-storm` tries to break it), `noteRead.ts` and `noteShow.ts` (its reading and its showing), `noteWords.ts` (what the page says).
- `src/sources/`: the phone's list of servers and URL checks.
- `src/links/`: `pastedLink.ts` (web: a link pasted into the app),
  `appLink.ts` (phone: web and `cadenza://` links), `kinds.ts` (shared table).
- `src/signin/`: `wording.ts` (sign-in page text), `appSignIn.ts` (the
  phone's PKCE sign-in and token refresh).
- `src/devices/`, `src/accounts/`: device approval, account admin wording.
- `src/format.ts`, `src/image.ts`: times and sizes; photo to WebP.
- `src/web.ts`: what only the web app uses, as `@cadenza/app-state/web`. The phone's bundler takes in every file
  `index.ts` names, used or not, and the phone's code has a size budget: a rule only the web needs goes here.
- `src/test/library.ts`: library fixtures, `@cadenza/app-state/test/library`.
- `src/test/noteServer.ts`: a server that keeps notes, in memory, `@cadenza/app-state/test/notes`.
  `e2e/src/together/note-fake.spec.ts` checks it against the real one.

## Commands

```sh
pnpm --filter @cadenza/app-state test
pnpm --filter @cadenza/app-state typecheck
```

## Rules

- Logic that a screen needs (what a row says, what counts as filtered, empty
  states) is a pure function here with a unit test; components render it.
- Stores take a `Client` and expose `getState`/`subscribe`; the apps wrap them
  in hooks.
- Add a name to `src/index.ts` only when an app imports it; knip fails on
  unused exports.
