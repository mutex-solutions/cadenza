# @cadenza/strings

Every user-facing sentence, keyed by screen (`S` in `src/index.ts`), so wording
stays consistent with the mock and can be translated later. No workspace imports.

## Commands

```sh
pnpm --filter @cadenza/strings test
```

## Rules

- Wording follows the design mock exactly: sentence case, plain words, one
  name per thing. Change the mock's words only with the owner.
- Sentences that depend on data (counts, names) are functions in
  `@cadenza/app-state`, not here.
