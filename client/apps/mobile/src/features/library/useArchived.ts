import { useCallback, useRef } from "react";
import { sawArchived, type LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, type AppContextValue } from "../../context";

/** Half a row on screen for half a second counts as seen. */
const SEEN = { itemVisiblePercentThreshold: 50, minimumViewTime: 500 };

/** Both menus and the Restore button move the row immediately. Undo checks the current filter again. */
export function useSetArchived(open?: AppContextValue, onChanged?: () => void) {
  const { sources, toast } = useShell();
  return useCallback(
    (source: string, id: string, on: boolean) => {
      const { library } = sources;
      const conn = open ?? sources.conns[source];
      const set = async (archived: boolean) => {
        const unreachable = !open && library.getState().libs.some((l) => l.source.id === source && !l.reachable);
        if (!conn || unreachable || conn.sync.getState().connection === "offline") {
          toast("You need a connection to do that.");
          return;
        }
        try {
          await conn.client.call("thread-status", { params: { id }, body: { status: archived ? "archived" : "active" } });
          if (archived === library.getState().filter.also.includes("archived")) library.returned(source, id);
          else library.removed(source, id);
          onChanged?.();
          if (archived === on) toast(on ? S.toast.archived : S.toast.restored, () => void set(!on));
        } catch (err) {
          toast(errorText(err));
        }
      };
      void set(on);
    },
    [sources, toast, open, onChanged],
  );
}

/** Archived in the library: bringing an artifact back, and telling its source which agents' archiving was seen. */
export function useArchived() {
  const { sources } = useShell();
  const now = useRef(sources);
  now.current = sources;
  // A list takes this function once, so it reads the connections as they are then.
  const seen = useRef(({ viewableItems }: { viewableItems: { item: LibraryRow }[] }) => {
    for (const { item: r } of viewableItems) {
      const client = r.kind === "item" && r.item.archived_by && now.current.conns[r.sourceId]?.client;
      if (client) sawArchived(client, [r.item]);
    }
  }).current;
  const set = useSetArchived();
  const restore = useCallback((source: string, id: string) => set(source, id, false), [set]);
  return { restore, list: { onViewableItemsChanged: seen, viewabilityConfig: SEEN } };
}
