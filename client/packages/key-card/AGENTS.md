# packages/key-card (@cadenza/key-card)

What the screens about keys for agents share on the web and the phone: checking a request, comparing words, and what a
device remembers of a computer. The feature is unfinished and switched off: `src/types.ts` has the interfaces,
`src/fake.ts` stands in for them. Only the lazy screens under `features/keys/` import it, never an app's first load.

- For tests, `./test/stories` answers the calls as a server does and `./test/trusting` takes the examples for signed. It
  checks nothing, so no app may import it.
- Only this package imports the crypto libraries (`@hpke/*`, `@noble/*`).
