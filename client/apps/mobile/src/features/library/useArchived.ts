import { useCallback, useRef } from "react";
import { sawArchived, type LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";

/** Half a row on screen for half a second counts as seen. */
const SEEN = { itemVisiblePercentThreshold: 50, minimumViewTime: 500 };

type Sources = ReturnType<typeof useShell>["sources"];

/** What you archive or bring back moves in the library at once; the Archived filter shows the other half. */
export function movedInLibrary({ library }: Sources, source: string, id: string, archived: boolean): void {
  if (archived === library.getState().filter.also.includes("archived")) library.returned(source, id);
  else library.removed(source, id);
}

/** Archived in the library: bringing an artifact back, and telling its source which agents' archiving was seen. */
export function useArchived() {
  const { sources, toast } = useShell();
  const now = useRef(sources);
  now.current = sources;
  // A list takes this function once, so it reads the connections as they are then.
  const seen = useRef(({ viewableItems }: { viewableItems: { item: LibraryRow }[] }) => {
    for (const { item: r } of viewableItems) {
      const client = r.kind === "item" && r.item.archived_by && now.current.conns[r.sourceId]?.client;
      if (client) sawArchived(client, [r.item]);
    }
  }).current;
  const set = useCallback(
    (source: string, id: string, status: "active" | "archived") => {
      const client = sources.conns[source]?.client;
      if (!client) return;
      client.call("thread-status", { params: { id }, body: { status } }).then(
        () => {
          const back = status === "active";
          movedInLibrary(sources, source, id, !back);
          toast(back ? S.toast.restored : S.toast.archived, () => set(source, id, back ? "archived" : "active"));
        },
        (e: unknown) => toast(errorText(e)),
      );
    },
    [sources, toast],
  );
  const restore = useCallback((source: string, id: string) => set(source, id, "active"), [set]);
  return { restore, list: { onViewableItemsChanged: seen, viewabilityConfig: SEEN } };
}
