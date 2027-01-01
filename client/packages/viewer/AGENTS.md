# @cadenza/viewer

Draws posts (templates and files) as plain DOM, sandboxes agent webpages and
picks spots for pinned comments. No framework. The web app imports its source;
the phone loads it as `viewer.js` inside a locked-down WebView.

## Map

- `src/viewer.ts`: `renderPost`, `renderAttachment`; `src/blocks/` draws
  template blocks (`renderBlock.ts` picks the block; one file per larger
  block), `src/media.ts` files, `src/diff.ts` diffs.
- `src/strip.ts`: the attachments side by side on a narrow screen: which one
  is on screen, moving to another, the strip's height.
- `src/sandbox.ts`: the sandboxed frame and CSP for agent webpages, and the
  one script of ours that runs in it; `src/page-port.ts` is the closed port to
  it. `src/lazy/inpage.ts` (loaded with the first webpage) follows the height
  that script reports (`lazy/page-height.ts`) and offers it the reader's
  theme as `--cz-*` variables. Nothing of the page is changed: a page that
  uses the variables matches the theme, any other is shown as made.
- `src/spots.ts`: pinned-comment spots.
- `src/opener.ts`: which pictures and videos open as a set, and the page's
  part a comment on one belongs to; `src/back.ts` closes with the browser's
  Back. The window itself is `src/lazy/media*.ts` (`media-stage.ts` has the
  fingers, wheel and zoom), loaded once a picture comes near the screen. The
  host's side is `ViewerOptions.media`; without it a picture opens its link.
- `src/try-again.ts`: a file that didn't load is asked for again, by itself, a moment after the host calls `loadMissed`,
  and with Try again. A host says in `ViewerOptions.away` that the server is out of reach, and gives a new link for `again`.
- `src/lazy.ts`, `src/lazy/`: charts (Vega-Lite) and diagrams (Mermaid),
  loaded only when scrolled into view; pages (`pages*.ts`: Contents, Find,
  links, folds, Back), loaded only when a post has a page map and the host
  passes `pages`. `src/paged.ts` is the core's small side of it.
- `src/theme-colors.ts`: the reader's colors for charts and diagrams, mixed until they can be read;
  `src/blocks/diagramColors.ts` gives them Mermaid's names. `src/blocks/redraw.ts` draws both again when the look
  changes, for a host that sets `followsLook`; the phone does it itself (`apps/mobile/src/lib/hostLook.ts`).
- `src/core.ts`: the public API. `src/iife.ts` exposes it as the
  `CadenzaViewer` global for the phone; `src/index.ts` is the web entry.

## Commands

```sh
pnpm --filter @cadenza/viewer test
pnpm --filter @cadenza/viewer build   # dist/viewer.js (+ pages, chart, diagram, inpage, media); fails if the core file grows past its cap
```

## Traps

- The phone calls `CadenzaViewer` from outside the TypeScript graph, so knip
  ignores unused exports of `core.ts`; removing one breaks the phone.
- A `vh` size works on the web only: the phone's WebView is as tall as its
  content. Give the phone its own size in `apps/mobile/src/lib/hostHtml.ts`,
  which also relies on the names `cz-webpage`, `cz-fullscreen`,
  `cz-fullscreen-btn` and `cz-over`, and sets `--cz-tall` (the height of a page that is
  sized by its frame).
- After any change to the script in `sandbox.ts`, its hash in
  `internal/adapters/webapp/headers.go` and `client/e2e/src/split.ts` must
  follow, or public pages run nothing (`TestPageLinksHash`).
- Agent webpages are untrusted: they run only in the frame from `sandbox.ts`.
  Don't widen its sandbox flags or CSP.
