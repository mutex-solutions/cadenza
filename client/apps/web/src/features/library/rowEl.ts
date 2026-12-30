import type { MouseEvent } from "react";

/** The element in a list that stands for one row. */
export function rowEl(list: ParentNode | null, id: string | undefined): HTMLElement | null {
  return id ? (list?.querySelector<HTMLElement>(`[data-row="${CSS.escape(id)}"]`) ?? null) : null;
}

/** Right-clicking a row opens its ⋯ menu instead of the browser's. */
export function openRowMenu(e: MouseEvent<HTMLLIElement> | Event) {
  const more = (e.currentTarget as HTMLLIElement).querySelector<HTMLButtonElement>(".row-more");
  if (!more) return;
  e.preventDefault();
  if (more.getAttribute("aria-expanded") !== "true") more.click();
}

/** Gives focus to a row that is about to come back to its place in the list. */
export function focusBack(list: ParentNode | null, id: string): void {
  setTimeout(() => rowEl(list, id)?.focus(), 0);
}
