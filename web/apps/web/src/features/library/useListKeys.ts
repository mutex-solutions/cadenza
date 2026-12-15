import { useEffect, useState, type RefObject } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useKeys } from "../../app/keys.tsx";
import { useStar } from "./useLibrary.ts";

/** pgup and pgdn move this many rows. */
const PAGE_ROWS = 10;

function rowEl(list: HTMLElement | null, id: string | undefined): HTMLElement | null {
  return id ? (list?.querySelector<HTMLElement>(`[data-row="${CSS.escape(id)}"]`) ?? null) : null;
}

/**
 * Moving through the library with keys (plan 5.6): the list is one Tab stop,
 * ↑ ↓ (j k), home end and pgup pgdn move inside it, enter opens, * stars and
 * . opens the row's menu. Returns the id of the row that takes Tab.
 */
export function useListKeys(list: RefObject<HTMLElement | null>, rows: LibraryItem[], currentId?: string): string | undefined {
  const [focused, setFocused] = useState<string | undefined>();
  const star = useStar();
  const fallback = rows.find((r) => r.id === currentId)?.id ?? rows[0]?.id;
  const tabbable = rows.some((r) => r.id === focused) ? focused : fallback;

  useEffect(() => {
    const el = list.current;
    if (!el) return;
    const on = (e: FocusEvent) => {
      const id = (e.target as HTMLElement).closest<HTMLElement>("[data-row]")?.dataset.row;
      if (id) setFocused(id);
    };
    el.addEventListener("focusin", on);
    return () => el.removeEventListener("focusin", on);
  }, [list, rows.length]);

  const inList = () => !!list.current?.contains(document.activeElement);
  const at = () => rows.findIndex((r) => r.id === tabbable);
  const go = (i: number) => {
    if (!inList() || !rows.length) return false;
    rowEl(list.current, rows[Math.max(0, Math.min(rows.length - 1, i))]?.id)?.focus();
  };
  const onRow = (f: (row: LibraryItem) => void) => () => {
    const row = inList() ? rows[at()] : undefined;
    if (!row) return false;
    f(row);
  };

  useKeys({
    "list-next": () => go(at() + 1),
    "list-prev": () => go(at() - 1),
    "list-first": () => go(0),
    "list-last": () => go(rows.length - 1),
    "list-page-down": () => go(at() + PAGE_ROWS),
    "list-page-up": () => go(at() - PAGE_ROWS),
    star: onRow(star),
    menu: onRow((r) => rowEl(list.current, r.id)?.parentElement?.querySelector<HTMLButtonElement>(".row-more")?.click()),
  });
  return tabbable;
}
