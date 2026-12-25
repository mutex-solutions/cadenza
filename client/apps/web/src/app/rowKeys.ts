/** Moving focus with the keys: the lists that take j and k. */
import type { RefObject } from "react";
import { inKeyList } from "./keyList.ts";
import { useKeys, type KeyHandlers } from "./keys.tsx";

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
    // In a radio group the arrows choose.
    const free = !inKeyList(active) && !active?.matches("input[type='radio']");
    if (!items.length || !(inside || (opts.main && free))) return false;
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
