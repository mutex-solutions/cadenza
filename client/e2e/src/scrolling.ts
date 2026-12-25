import type { Page } from "@playwright/test";

/** How many frames in a row nothing may move for the page to stand still. */
const STILL_FRAMES = 10;

/** standsStill waits until a scroll that has begun is over: the page and its main part keep their place. */
export function standsStill(page: Page): Promise<void> {
  return page.evaluate(
    (frames) =>
      new Promise<void>((done) => {
        const place = () => `${document.scrollingElement?.scrollTop} ${document.querySelector("main")?.scrollTop}`;
        let last = place();
        let still = 0;
        const look = () => {
          const now = place();
          still = now === last ? still + 1 : 0;
          last = now;
          if (still >= frames) done();
          else requestAnimationFrame(look);
        };
        requestAnimationFrame(look);
      }),
    STILL_FRAMES,
  );
}
