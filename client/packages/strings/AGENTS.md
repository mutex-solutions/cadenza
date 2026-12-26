# @cadenza/strings

Every user-facing sentence, keyed by screen (`S`; one file per screen in `src/screens/`), so wording
stays consistent with the mock and can be translated later. No workspace imports. The web app loads a screen's
words with that screen, so give a new screen its own file and never pass `S` around whole. The note
editor's words are not in `S`: it takes them from `@cadenza/strings/noteEditor`, as its page on the phone is a
committed file, which other words would make stale.

## Commands

```sh
pnpm --filter @cadenza/strings test
```

## Rules

- Wording follows the design mock exactly: sentence case, plain words, one
  name per thing. Change the mock's words only with the owner.
- Sentences that depend on data (counts, names) are functions in
  `@cadenza/app-state`, not here.
