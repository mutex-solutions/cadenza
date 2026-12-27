import { useContext, useEffect, useRef, useState, type RefObject } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useLateKeys } from "../../app/keys.tsx";
import { PathBase } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { focusBack, rowEl } from "./rowEl.ts";
import { useStar } from "./useLibrary.ts";

/** Whether the whole row is in the window. */
function inWindow(el: HTMLElement): boolean {
  const r = el.getBoundingClientRect();
  return r.top >= 0 && r.bottom <= window.innerHeight;
}

/**
 * Moving through the library with keys: the list is one Tab stop; j k (↓ ↑), gg G (home end) and ctrl D U (pgdn pgup)
 * move inside it, o or enter opens, s stars, S shares, y copies the link and . opens the row's menu. Returns the id of
 * the row that takes Tab.
 */
export function useListKeys(list: RefObject<HTMLElement | null>, rows: LibraryItem[], currentId?: string): string | undefined {
  const [focused, setFocused] = useState<string | undefined>();
  const last = useRef<{ id: string; at: number; el: HTMLElement }>(undefined);
  const setStar = useStar();
  /** The row s was pressed on last, as it is now, and the row that focus went to when it left its place. */
  const starred = useRef<{ row: LibraryItem; until: number; heir?: string }>(undefined);
  // Pressed again right away, s takes the star back, also when another row has focus since.
  const star = (row: LibraryItem) => {
    const was = starred.current;
    const again = was?.heir === row.id && performance.now() < was.until ? was.row : row;
    starred.current = { row: { ...again, starred: !again.starred }, until: performance.now() + 1500 };
    setStar(again);
    if (again !== row) focusBack(list.current, again.id);
  };
  const services = useServices();
  const base = useContext(PathBase);
  const fallback = rows.find((r) => r.id === currentId)?.id ?? rows[0]?.id;
  const tabbable = rows.some((r) => r.id === focused) ? focused : fallback;

  useEffect(() => {
    const el = list.current;
    if (!el) return;
    const all = () => [...el.querySelectorAll<HTMLElement>("[data-row]")];
    const on = (e: FocusEvent) => {
      const row = (e.target as HTMLElement).closest("li")?.querySelector<HTMLElement>("[data-row]");
      const id = row?.dataset.row;
      if (id) setFocused(id);
      if (starred.current?.heir !== id) starred.current = undefined;
      last.current = row && id ? { id, at: all().indexOf(row), el: e.target as HTMLElement } : undefined;
    };
    // A row that moves (a star puts it in Starred) or goes away takes focus with it: give it back to the row where you
    // still see it, or to the one that took its place, so that you stay where you are reading.
    const restore = () => {
      const was = last.current;
      const has = document.activeElement;
      if (!was || was.el.isConnected || (has && has !== document.body)) return;
      last.current = undefined;
      const row = rowEl(el, was.id);
      if (row && inWindow(row)) return row.focus();
      const now = all();
      // Gone to a place further up, it pushed the others down by one.
      const at = row && now.indexOf(row) <= was.at ? was.at + 1 : was.at;
      const heir = now[Math.min(at, now.length - 1)];
      if (starred.current?.row.id === was.id) starred.current.heir = heir?.dataset.row;
      heir?.focus();
    };
    const seen = new MutationObserver(restore);
    el.addEventListener("focusin", on);
    // Restoring focus after the row count changed also sets the Tab stop for the next shortcut.
    restore();
    seen.observe(el, { childList: true, subtree: true });
    return () => {
      el.removeEventListener("focusin", on);
      seen.disconnect();
    };
  }, [list, rows.length]);

  useLateKeys((late) => late.rowKeys({ list: list.current, rows, tabbable, base, star, services }));
  return tabbable;
}
