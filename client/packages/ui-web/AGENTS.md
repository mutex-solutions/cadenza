# @cadenza/ui-web

Web building blocks the web app composes: `Menu`/`MenuItem` (dropdown),
`Dialog`, `Toaster`/`ToastView`, `Icon`/`Logo`, `ErrorText`, the `useAction`
hook, and focus helpers. React, no app logic.

## Map

- `src/Menu.tsx`, `src/Dialog.tsx`, `src/ToastView.tsx`, `src/Icon.tsx`,
  `src/ErrorText.tsx`: one component each.
- `src/StartIcon.tsx`: the icons of the web app's first screen; `Icon` draws every icon and stays out of its first load.
- `src/MenuButton.tsx`: a menu's button alone, for a menu that loads after it (the web app's `LateMenu`).
- `src/useAction.ts`: runs an action, tracking busy state and the last error.
- `src/toaster.ts`: the toast queue (timing, undo).
- `src/focus.ts`: focus trap and roving focus used by Menu and Dialog.
- `src/ui.css`: their styles, exported as `@cadenza/ui-web/ui.css`.

## Commands

```sh
pnpm --filter @cadenza/ui-web test   # Vitest + Testing Library on happy-dom
```

## Traps

- Keyboard and screen-reader behaviour is the contract here: keep the tests on
  roles, names and focus, not markup.
- May import only app-transport, app-state, tokens, keys and strings.
