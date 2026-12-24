import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";
import { buildSections, rowOrder, type LibraryState, type Section } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";

/** The library's state; re-renders on every change. Fetches the first page once. */
export function useLibrary(): LibraryState {
  const { library } = useServices();
  const state = useSyncExternalStore(library.subscribe, library.getState);
  useEffect(() => {
    if (!library.getState().ready && !library.getState().loading) void library.reload();
  }, [library]);
  return state;
}

/** The headings and rows to show, and the rows in on-screen order (for keys); `also` names groups that show with no rows. */
export function useSections(state: LibraryState, also = ""): { sections: Section[]; rows: LibraryItem[] } {
  return useMemo(() => {
    const keys = also ? also.split("\n") : [];
    const sections = buildSections(state.items, state.groupBy, state.counts, state.filters.q.trim() !== "", keys, state.starred);
    return { sections, rows: rowOrder(sections) };
  }, [state.items, state.groupBy, state.counts, state.filters.q, state.starred, also]);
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
      if (item.author === "shared" || item.shared_url) return;
      const on = !item.starred;
      const run = (v: boolean) => library.setStar(item.id, v).catch(() => toaster.show(S.toast.starFailed));
      void run(on);
      toaster.show(on ? S.toast.starred : S.toast.unstarred, () => void run(!on));
    },
    [library, toaster],
  );
}
