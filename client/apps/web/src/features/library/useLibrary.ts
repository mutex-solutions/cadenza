import { useCallback, useEffect, useMemo, useReducer, useSyncExternalStore } from "react";
import { buildSections, hasBoxes, isFiltered, isOriginal, noAnswerText, rowOrder, type Section } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";
import { focusBack } from "./rowEl.ts";
import { useSources } from "../sources/useSources.ts";

/** The library's state; re-renders on every change. Fetches the first page once. */
export function useLibrary(): LibraryState {
  const { library } = useServices();
  const state = useSyncExternalStore(library.subscribe, library.getState);
  useEffect(() => {
    if (!library.getState().ready && !library.getState().loading) void library.reload();
  }, [library]);
  return state;
}

interface Sections {
  sections: Section[];
  /** The rows in on-screen order, for keys. */
  rows: LibraryItem[];
  /** Five rows per session, and groups you can fold: not while anything narrows the list. */
  limited: boolean;
  /** The rows that show whatever is folded or not loaded: the open artifact, and the one Show went to. */
  always: LibraryItem[];
}

/** When today began. Draws the list again at midnight, also when nothing else happens. */
function useToday(): number {
  const [, draw] = useReducer((n: number) => n + 1, 0);
  const today = new Date().setHours(0, 0, 0, 0);
  useEffect(() => {
    // The calendar's own day, which can have 23 hours or 25; a second later, so it has surely begun.
    const timer = setTimeout(draw, new Date(today).setHours(24, 0, 1, 0) - Date.now());
    return () => clearTimeout(timer);
  }, [today]);
  return today;
}

/** The headings and rows to show; `also` names groups that show with no rows. */
export function useSections(state: LibraryState, also = "", currentId?: string): Sections {
  const { items, groupBy, counts, filters, starred, view, brought } = state;
  const searched = state.answered.q;
  // One source alone is a filter too.
  const oneSource = useSources().only !== null;
  // By date the headings change at midnight.
  const today = useToday();
  return useMemo(() => {
    // Keep the current rows in their groups until the search results replace them.
    const answered = { ...filters, q: searched };
    const boxes = hasBoxes(answered, groupBy) && !oneSource;
    const known = isFiltered(answered) ? items : [...items, ...view.waiting, ...starred, ...(view.open ? [view.open] : [])];
    const always = [...new Set([currentId, brought])].flatMap((id) => known.find((i) => i.id === id) ?? []);
    const sections = buildSections(items, groupBy, {
      counts,
      searching: searched.trim() !== "",
      // In a filter the star stays beside its row, as on the phone.
      inlineStars: !boxes,
      also: also ? also.split("\n") : [],
      beyond: starred,
      view,
      boxes,
      always,
      now: Math.max(today, Date.now()),
    });
    return { sections, rows: rowOrder(sections), limited: boxes, always };
  }, [items, groupBy, counts, filters, searched, starred, view, brought, also, oneSource, currentId, today]);
}

/** A CLI's name for filter tags, from the counts the server sent. */
export function useMachineName(state: LibraryState): (id: string) => string {
  return useCallback((id: string) => state.counts?.clients.find((m) => m.key === `m:${id}`)?.name ?? id, [state.counts]);
}

/** Stars or unstars with a message and Undo; says so when the server refuses. */
export function useStar(): (item: LibraryItem) => void {
  const { library, toaster } = useServices();
  return useCallback(
    (item: LibraryItem) => {
      if ((item.author === "shared" && !isOriginal(item)) || item.shared_url) return;
      const on = !item.starred;
      const run = (v: boolean) => library.setStar(item.id, v).catch((e: unknown) => toaster.show(noAnswerText(e) ?? S.toast.starFailed));
      void run(on);
      toaster.show(on ? S.toast.starred : S.toast.unstarred, () => {
        void run(!on);
        focusBack(document.querySelector(".lib-main"), item.id);
      });
    },
    [library, toaster],
  );
}
