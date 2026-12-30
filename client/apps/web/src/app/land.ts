/** Where focus lands after a jump to another screen. */
import type { LibraryStore } from "@cadenza/app-state/web";
import { navigateBack } from "./router.tsx";
import { rowBeside } from "./rowsShown.ts";

const LAND_FOR = 2500;
/** The library still says "Loading…": its rows come later. */
const LOADING = ".lib-main > p.lib-msg";

/** The library's row that Tab reaches, once the list is loaded. */
export const LIBRARY_ROW = ".lib-main .lib-list:not([aria-busy='true']) [data-row][tabindex='0']";

/** From an artifact that is gone to the library: where you were in it, with focus on the row that took its place. */
export function landWithout(id: string, library: LibraryStore): void {
  const beside = rowBeside(library, id);
  navigateBack("/");
  land(beside ? `.lib-main [data-row="${CSS.escape(beside)}"]` : LIBRARY_ROW);
}

/**
 * Puts focus on the first of the selectors that is on the page, waiting for the screen a jump leads to. A better
 * match that shows up later takes over, and a library that still loads is waited for. It stops as soon as the reader
 * presses a key, clicks or moves focus.
 */
export function land(...selectors: string[]): void {
  landUntil(selectors);
}

export function landUntil(selectors: string[], missed?: () => void): () => void {
  const from = document.activeElement;
  let got: HTMLElement | null = null;
  let rank = selectors.length;
  const stop = () => {
    seen.disconnect();
    clearTimeout(first);
    clearTimeout(timer);
    document.removeEventListener("keydown", stop, true);
    document.removeEventListener("pointerdown", stop, true);
  };
  const attempt = () => {
    const at = document.activeElement;
    if (at && at !== document.body && at !== from && at !== got) return stop();
    if (got && (!got.isConnected || at !== got)) [got, rank] = [null, selectors.length];
    for (let i = 0; i < rank; i++) {
      // The screen being left can still be in the page, hidden, while the next one loads: focus doesn't take there,
      // except in Safari, which gives it to a hidden link and drops it with the old screen.
      const el = [...document.querySelectorAll<HTMLElement>(selectors[i] as string)].find((e) => {
        if (e.checkVisibility?.() === false) return false;
        e.focus();
        return document.activeElement === e;
      });
      if (!el) continue;
      [got, rank] = [el, i];
      break;
    }
    if (rank === 0) stop();
  };
  const seen = new MutationObserver(attempt);
  seen.observe(document.body, { childList: true, subtree: true, attributes: true });
  // After the screen has taken in the change that led here, so a list about to reload doesn't count.
  const first = setTimeout(attempt, 0);
  const expire = () => {
    if (rank === 0 || !document.querySelector(LOADING)) {
      stop();
      if (rank) missed?.();
      return;
    }
    timer = setTimeout(expire, LAND_FOR);
  };
  let timer = setTimeout(expire, LAND_FOR);
  document.addEventListener("keydown", stop, true);
  document.addEventListener("pointerdown", stop, true);
  return stop;
}
