# packages/key-card (@cadenza/key-card)

What the screens about keys for agents share on the web and the phone: checking a request, comparing words, and what a
device remembers of a computer. The feature is unfinished and switched off: `src/types.ts` has the interfaces, each app's
`features/keys/pinStore.ts` says where the pins are kept. Only the lazy screens under `features/keys/` import the package,
never an app's first load.

- For tests, `./test/stories` answers the calls as a server does and `./test/trusting` takes the examples for signed. It
  checks nothing, so no app may import it.
- `./test/helper` is the made-up helper with its private key: it opens what a screen sent.
- `./seal` seals a key, with the large libraries for it. Only the web imports it, and lint keeps the phone from it: the phone can't open the field for a key
  before a build of the app brings the parts for that (`features/keys/phone.ts`), and would only get larger.
- Only this package imports the crypto libraries (`@hpke/*`, `@noble/*`).
