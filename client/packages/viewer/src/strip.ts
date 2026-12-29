/** The strip of a post's attachments: which one is on screen, moving to another, and, side by side, its height. */
import { glide } from "./dom.ts";
import { keepFile } from "./keep-file.ts";

export interface Strip {
  at(): number;
  show(i: number): void;
  stop(): void;
}

/** Follows the strip. `shown` hears which attachment is on screen. */
export function strip(track: HTMLElement, sections: HTMLElement[], shown: (i: number) => void): Strip {
  let current = 0;
  let width = 0;
  // Side by side, the strip is as tall as the attachment on screen, not as the tallest (styles.ts uses it only there).
  const fit = () => {
    width = track.clientWidth;
    const h = sections[current]?.offsetHeight;
    if (h) track.style.setProperty("--cz-strip-h", `${h}px`);
    else track.style.removeProperty("--cz-strip-h");
  };
  const set = (i: number) => {
    current = Math.max(0, Math.min(sections.length - 1, i));
    shown(current);
    fit();
  };
  const RO = track.ownerDocument.defaultView?.ResizeObserver;
  const grown = RO && sections.length > 1 ? new RO(fit) : undefined;
  sections.forEach((s) => grown?.observe(s));
  set(0);
  // While the strip moves to the attachment asked for, the ones it passes are not taken for the one on screen.
  let going: number | undefined;
  const onScroll = () => {
    const w = track.clientWidth;
    // Another width: the browser moved the strip, not the reader. Safari goes to the last file. keepFile puts it back.
    const moved = width > 0 && w !== width;
    width = w;
    if (moved || w <= 0 || track.scrollWidth <= w) return;
    const at = Math.round(track.scrollLeft / w);
    if (going !== undefined && going !== at) return;
    going = undefined;
    set(at);
  };
  const byHand = () => (going = undefined);
  track.addEventListener("pointerdown", byHand, { passive: true });
  track.addEventListener("scroll", onScroll, { passive: true });
  const kept = keepFile(track, sections, { get: () => current, set });
  return {
    at: () => current,
    show(i) {
      set(i);
      going = current;
      const s = sections[current];
      // Only sideways: the page itself stays where it is.
      if (s && typeof track.scrollTo === "function") track.scrollTo({ left: s.offsetLeft - track.offsetLeft, behavior: glide() });
    },
    stop() {
      grown?.disconnect();
      track.removeEventListener("scroll", onScroll);
      track.removeEventListener("pointerdown", byHand);
      kept();
    },
  };
}
