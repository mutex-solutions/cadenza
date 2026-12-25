# @cadenza/tokens

Theme and font tokens from one place: ten colour schemes in light
and dark, font pairs, and the CSS variables the web app uses. No workspace
imports.

## Map

- `src/schemes.ts`: each scheme's base colours. `src/mixes.ts` mixes the rest
  (lines, tints, surfaces) the same way for every scheme; `src/color.ts` does
  the colour maths.
- `src/fonts.ts`: font pairs and the fallback stacks. `src/fallbacks.ts`: the device font that stands in for each
  web font while it loads, stretched to its size.
- `src/ids.ts`: the names and defaults alone; startup code uses only these, so no colour table is in the first load.
- `src/look.ts` (`@cadenza/tokens/look`): the saved look (scheme, mode, font pair) and its defaults.
- `src/css.ts`: `themeCss`, the CSS variables for every scheme.
- `src/test/readability.ts`: the contrast check the tests run on every scheme.

## Commands

```sh
pnpm --filter @cadenza/tokens test
pnpm --filter @cadenza/web gen:tokens   # after any change: rewrites apps/web/src/theme/tokens.gen.css
```

## Traps

- `tokens.gen.css` is committed; regenerate it in the same change.
- A new scheme must pass the readability test in light and dark.
