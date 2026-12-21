/** Moving focus with the keys: lists that take j and k, and where focus lands after a jump. */
import type { RefObject } from "react";
import { useKeys, type KeyHandlers } from "./keys.tsx";

/** A list the keys move in carries this attribute; with focus inside one, j and k belong to it. */
const KEY_LIST_ATTR = "data-keylist";

export function inKeyList(el: Element | null = document.activeElement): boolean {
  return !!el?.closest(`[${KEY_LIST_ATTR}]`);
}

const LAND_FOR = 2500;

/**
 * Puts focus on the first of the selectors that is on the page, waiting for the screen a jump leads to. A better
 * match that shows up later takes over; it stops as soon as the reader presses a key, clicks or moves focus.
 */
export function land(...selectors: string[]): void {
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
      // The screen being left can still be in the page, hidden, while the next one loads: focus doesn't take there.
      const el = [...document.querySelectorAll<HTMLElement>(selectors[i] as string)].find((e) => {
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
  const timer = setTimeout(stop, LAND_FOR);
  document.addEventListener("keydown", stop, true);
  document.addEventListener("pointerdown", stop, true);
}

function clamp(i: number, n: number): number {
  return Math.max(0, Math.min(n - 1, i));
}

/**
 * j k, gg and G over the links of a list: focus moves, o or enter opens. A `main` list (the sections of Settings)
 * also takes the keys when focus is in no list at all, starting from the section that is open.
 */
export function useRowKeys(root: RefObject<HTMLElement | null>, selector: string, opts: { main?: boolean; pages?: number } = {}): void {
  const move = (pick: (at: number, n: number) => number) => () => {
    const el = root.current;
    const items = el ? [...el.querySelectorAll<HTMLElement>(selector)] : [];
    const active = document.activeElement;
    const inside = !!el?.contains(active);
    if (!items.length || !(inside || (opts.main && !inKeyList(active)))) return false;
    const at = items.findIndex((it) => it === active || it.contains(active));
    const start = at >= 0 ? at : items.findIndex((it) => it.matches("[aria-current]"));
    items[clamp(pick(Math.max(0, start), items.length), items.length)]?.focus();
  };
  const handlers: KeyHandlers = {
    "list-next": move((i) => i + 1),
    "list-prev": move((i) => i - 1),
    "list-first": move(() => 0),
    "list-last": move((_, n) => n - 1),
  };
  if (opts.pages) {
    const by = opts.pages;
    handlers["list-page-down"] = move((i) => i + by);
    handlers["list-page-up"] = move((i) => i - by);
  }
  useKeys(handlers);
}

/**
 * With focus in no list, the list keys go to the screen's main list: j k and half a page start at `first`
 * (the row Tab would reach), gg and G at its first and last row.
 */
export function useEnterList(first: string, rows: string): void {
  const enter = (pick: (els: HTMLElement[]) => HTMLElement | undefined) => () => {
    if (inKeyList()) return false;
    const el = pick([...document.querySelectorAll<HTMLElement>(rows)]);
    if (!el) return false;
    el.focus();
  };
  const start = enter((els) => document.querySelector<HTMLElement>(first) ?? els[0]);
  useKeys({
    "list-next": start,
    "list-prev": start,
    "list-page-down": start,
    "list-page-up": start,
    "list-first": enter((els) => els[0]),
    "list-last": enter((els) => els[els.length - 1]),
  });
}
