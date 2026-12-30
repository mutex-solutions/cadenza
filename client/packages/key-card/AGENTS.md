# packages/key-card (@cadenza/key-card)

What the screens about keys for agents share on the web and the phone: checking a request, comparing words, and what a
device remembers of a computer. The feature is unfinished and switched off: `src/types.ts` has the interfaces, each app's
`features/keys/pinStore.ts` says where the pins are kept. Only the lazy screens under `features/keys/` import the package,
never an app's first load.

- `./test/helper` is the made-up helper with its private key: it opens what a screen sent.
- `./seal` seals a key, with the large libraries for it. Only the lazy screens of each app import it (`features/keys/`).
- Only this package imports the crypto libraries (`@hpke/*`, `@noble/*`).
