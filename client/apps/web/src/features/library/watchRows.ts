import type { RefObject } from "react";
import { rowEl } from "./rowEl.ts";
import type { Starred } from "./rowKeys.ts";

export interface FocusedRow {
  id: string;
  at: number;
  el: HTMLElement;
  group: Element | null;
}

/** Whether the whole row is in the window. */
function inWindow(el: HTMLElement): boolean {
  const r = el.getBoundingClientRect();
  return r.top >= 0 && r.bottom <= window.innerHeight;
}

/** Track the list's Tab stop and put focus back when the row moves to another group. */
export function watchRows(
  el: HTMLElement,
  last: RefObject<FocusedRow | undefined>,
  starred: RefObject<Starred | undefined>,
  setFocused: (id: string) => void,
) {
  const all = () => [...el.querySelectorAll<HTMLElement>("[data-row]")];
  const remember = (target: HTMLElement) => {
    const row = target.closest("li")?.querySelector<HTMLElement>("[data-row]");
    const id = row?.dataset.row;
    if (id) setFocused(id);
    if (starred.current?.heir !== id) starred.current = undefined;
    last.current = row && id ? { id, at: all().indexOf(row), el: target, group: row.closest("ul") } : undefined;
  };
  const on = (e: FocusEvent) => remember(e.target as HTMLElement);
  // A row that moves (a star puts it in Starred) or goes away takes focus with it: give it back to the row where you
  // still see it, or to the one that took its place, so that you stay where you are reading.
  const restore = () => {
    const was = last.current;
    const has = document.activeElement;
    // Moving the same link into another group also drops browser focus.
    if (!was || (was.el.isConnected && was.el.closest("ul") === was.group) || (has && has !== document.body)) return;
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
  // Focus may have landed before the keys arrived.
  if (document.activeElement instanceof HTMLElement && el.contains(document.activeElement)) remember(document.activeElement);
  restore();
  seen.observe(el, { childList: true, subtree: true });
  return () => {
    el.removeEventListener("focusin", on);
    seen.disconnect();
  };
}
