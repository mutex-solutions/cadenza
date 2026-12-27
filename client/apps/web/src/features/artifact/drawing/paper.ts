// The paper a drawing lies on in dark. The editor and its pictures are made for white paper and turned dark by the
// editor's own filter, so the theme's sheet is asked for as the colour that this filter makes it from.
import { useSyncExternalStore } from "react";

const WHITE = "#ffffff";

/** hue-rotate(180deg), which undoes itself. */
const TURN = [
  [-0.574, 1.43, 0.144],
  [0.426, 0.43, 0.144],
  [0.426, 1.43, -0.856],
];

/**
 * The colour that invert(93%) hue-rotate(180deg) turns into `sheet` (#rrggbb), or white, which it makes #121212.
 * @internal
 */
export function paperFor(sheet: string): string {
  if (!/^#[0-9a-f]{6}$/i.test(sheet)) return WHITE;
  const part = (i: number) => parseInt(sheet.slice(1 + 2 * i, 3 + 2 * i), 16) / 255;
  const light = TURN.map((row) => (0.93 - row.reduce((sum, k, i) => sum + k * part(i), 0)) / 0.86);
  return (
    "#" +
    light
      .map((v) =>
        Math.round(255 * Math.min(1, Math.max(0, v)))
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")
  );
}

function watch(changed: () => void) {
  const look = new MutationObserver(changed);
  look.observe(document.documentElement, { attributes: true });
  return () => look.disconnect();
}

function paperNow(): string {
  const root = document.documentElement;
  if (root.getAttribute("data-mode") !== "dark") return WHITE;
  return paperFor(getComputedStyle(root).getPropertyValue("--sheet").trim());
}

/** Follows the theme while it is on the screen. `drawn`: there is a drawing to lay on it. */
export const usePaper = (drawn = true) => useSyncExternalStore(watch, () => (drawn ? paperNow() : WHITE));
