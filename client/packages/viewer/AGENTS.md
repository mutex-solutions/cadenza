# @cadenza/viewer

Draws posts (templates and files) as plain DOM, sandboxes agent webpages and
picks spots for pinned comments. No framework. The web app imports its source;
the phone loads it as `viewer.js` inside a locked-down WebView.

## Map

- `src/viewer.ts`: `renderPost`, `renderAttachment`; `src/blocks/` draws
  template blocks (`renderBlock.ts` picks the block; one file per larger
  block), `src/media.ts` files, `src/diff.ts` diffs.
- `src/sandbox.ts`: the sandboxed frame and CSP for agent webpages.
- `src/spots.ts`: pinned-comment spots.
- `src/lazy.ts`, `src/lazy/`: charts (Vega-Lite) and diagrams (Mermaid),
  loaded only when scrolled into view; pages (`pages*.ts`: Contents, Find,
  links, folds, Back), loaded only when a post has a page map and the host
  passes `pages`. `src/paged.ts` is the core's small side of it.
- `src/core.ts`: the public API. `src/iife.ts` exposes it as the
  `CadenzaViewer` global for the phone; `src/index.ts` is the web entry.

## Commands

```sh
pnpm --filter @cadenza/viewer test
pnpm --filter @cadenza/viewer build   # dist/viewer.js (+ pages, chart, diagram); fails if the core file grows past its cap
```

## Traps

- The phone calls `CadenzaViewer` from outside the TypeScript graph, so knip
  ignores unused exports of `core.ts`; removing one breaks the phone.
- A `vh` size works on the web only: the phone's WebView is as tall as its
  content. Give the phone its own size in `apps/mobile/src/lib/hostHtml.ts`,
  which also relies on the names `cz-webpage`, `cz-fullscreen`,
  `cz-fullscreen-btn` and `cz-frame-wrap`.
- Agent webpages are untrusted: they run only in the frame from `sandbox.ts`.
  Don't widen its sandbox flags or CSP.
