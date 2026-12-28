// How the library list draws a row. Scrolling, a reload or a redraw of the screen draws only the rows that changed.
import { useCallback, useRef, type ComponentRef, type Ref } from "react";
import type { View as RowView } from "react-native";
import { foundVersion, linkOpened, rowNewLabel, type LibraryRow, type RecentEntry, type SourceLibrary } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { BoxRow, type BoxActions } from "./BoxRow";
import { LibraryItemRow } from "./LibraryItemRow";

interface View {
  rows: readonly LibraryRow[];
  now: number;
  libs: SourceLibrary[];
  /** A search or a filter shows every match: nothing folds there. */
  foldable: boolean;
}

interface Options {
  selected?: { source: string; id: string } | null;
  /** What this phone opened, for the new marks. */
  opened: RecentEntry[];
  /** "From Long", for each copy sent to you, by "source/artifact". */
  senders: Record<string, string>;
  boxes: BoxActions;
  /** The row Back returns a screen reader to: which one it was, and that one is opened now. */
  back: { refOf: (key: string) => Ref<ComponentRef<typeof RowView>> | undefined; opened: (key: string) => void };
  /** post: the version a search found its words in. */
  onOpen: (source: string, id: string, post?: string) => void;
  onOpenLink: (text: string) => void;
  onMenu: (row: { source: string; item: LibraryItem }) => void;
  onRestore: (source: string, id: string) => void;
}

/** The list's renderItem. Its rows keep the same handlers for as long as they show; those run the newest options. */
export function useRowRenderer({ rows, now, libs, foldable }: View, options: Options) {
  const { sources, recent } = useShell();
  const latest = useRef({ options, recent });
  latest.current = { options, recent };
  const open = useCallback((sourceId: string, it: LibraryItem) => {
    const { options: o, recent: opening } = latest.current;
    o.back.opened(`${sourceId}/${it.id}`);
    if (it.author === "shared" && it.shared_url) {
      const link = linkOpened(it.shared_url, it.title);
      if (link) opening?.opened(link);
      o.onOpenLink(it.shared_url);
    } else o.onOpen(sourceId, it.id, foundVersion(it));
  }, []);
  const menu = useCallback((source: string, item: LibraryItem) => latest.current.options.onMenu({ source, item }), []);
  const restore = useCallback((source: string, item: LibraryItem) => latest.current.options.onRestore(source, item.id), []);
  const { opened, senders, boxes } = options;
  const { refOf } = options.back;
  const { conns } = sources;
  const selected = options.selected ? `${options.selected.source}/${options.selected.id}` : "";

  return useCallback(
    ({ item: r, index }: { item: LibraryRow; index: number }) => {
      if (r.kind !== "item") return <BoxRow row={r} rows={rows} index={index} actions={boxes} foldable={foldable} />;
      const key = `${r.sourceId}/${r.item.id}`;
      return (
        <LibraryItemRow
          item={r.item}
          sourceId={r.sourceId}
          sourceName={r.showSource ? libs.find((l) => l.source.id === r.sourceId)?.source.name : undefined}
          selected={selected === key}
          // A group runs while rows are items.
          first={rows[index - 1]?.kind !== "item"}
          last={rows[index + 1]?.kind !== "item"}
          now={now}
          thumbs={conns[r.sourceId]?.thumbs}
          newLabel={rowNewLabel(r.item, opened, r.sourceId)}
          done={r.done}
          said={r.said}
          from={r.item.author === "shared" ? senders[key] : undefined}
          rowRef={refOf(key)}
          onOpen={open}
          onMenu={menu}
          onRestore={restore}
        />
      );
    },
    [rows, now, libs, foldable, conns, opened, senders, boxes, selected, refOf, open, menu, restore],
  );
}
