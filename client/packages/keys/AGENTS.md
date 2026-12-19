# @cadenza/keys

The keyboard registry (ADR-0009): every action's keys, the `?` help list,
and matching a key event to an action. No workspace imports, no DOM types
beyond a key-event shape.

## Map

- `src/list.ts`: `KEY_LIST`, every action with its keys and help text, grouped.
- `src/combo.ts`: parsing `"Shift+R"`-style combos and matching events.
- `src/registry.ts`: `actionsFor`, which actions a key event triggers.

## Commands

```sh
pnpm --filter @cadenza/keys test
```

## Traps

- A new shortcut goes in `KEY_LIST` only; the help dialog and the matcher read it.
- Character keys never fire while focus is in a text field (`typing` in
  `registry.ts`, `isCharacterKey` in `combo.ts`).
