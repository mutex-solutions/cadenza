/** The list keys while focus is in no list, for the library: it shows first, so this is apart from rowKeys.ts. */
import { inKeyList } from "./keyList.ts";
import { useKeys } from "./keys.tsx";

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
