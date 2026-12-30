// How the library list draws a row. Scrolling, a reload or a redraw of the screen draws only the rows that changed.
import { useCallback, useRef, type ComponentRef, type Ref } from "react";
import type { View as RowView } from "react-native";
import {
  sourceWords,
  foundVersion,
  linkOpened,
  pageFrom,
  rowNewLabel,
  type LibraryRow,
  type RecentEntry,
  type SourceLibrary,
} from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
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

/** The page of a copy sent to you; null when its link is no page of its source, undefined for what isn't such a copy. */
function copyPage(it: LibraryItem, client: Client | undefined) {
  if (it.author !== "shared" || !it.shared_url) return undefined;
  return client && !pageFrom(client, it.shared_url) ? null : linkOpened(it.shared_url, it.title);
}

/** The list's renderItem. Its rows keep the same handlers for as long as they show; those run the newest options. */
export function useRowRenderer({ rows, now, libs, foldable }: View, options: Options) {
  const { sources, recent } = useShell();
  const { conns } = sources;
  const latest = useRef({ options, recent, conns });
  latest.current = { options, recent, conns };
  const open = useCallback((sourceId: string, it: LibraryItem) => {
    const { options: o, recent: opening } = latest.current;
    const link = copyPage(it, latest.current.conns[sourceId]?.client);
    if (link === null) return;
    o.back.opened(`${sourceId}/${it.id}`);
    if (link && it.shared_url) {
      opening?.opened(link);
      o.onOpenLink(it.shared_url);
    } else o.onOpen(sourceId, it.id, foundVersion(it));
  }, []);
  const menu = useCallback((source: string, item: LibraryItem) => latest.current.options.onMenu({ source, item }), []);
  const restore = useCallback((source: string, item: LibraryItem) => latest.current.options.onRestore(source, item.id), []);
  const { opened, senders, boxes } = options;
  const { refOf } = options.back;
  const selected = options.selected ? `${options.selected.source}/${options.selected.id}` : "";

  return useCallback(
    ({ item: r, index }: { item: LibraryRow; index: number }) => {
      if (r.kind !== "item") return <BoxRow row={r} rows={rows} index={index} actions={boxes} foldable={foldable} />;
      const source = r.showSource ? libs.find((l) => l.source.id === r.sourceId)?.source : undefined;
      const name = source && sourceWords(sources.list, source);
      const key = `${r.sourceId}/${r.item.id}`;
      return (
        <LibraryItemRow
          item={r.item}
          sourceId={r.sourceId}
          sourceName={name === source?.name ? name : undefined}
          sourceLine={name !== source?.name ? name : undefined}
          selected={selected === key}
          // A group runs while rows are items.
          first={rows[index - 1]?.kind !== "item"}
          last={rows[index + 1]?.kind !== "item"}
          now={now}
          thumbs={conns[r.sourceId]?.thumbs}
          newLabel={rowNewLabel(r.item, opened, r.sourceId)}
          done={r.done}
          plain={copyPage(r.item, conns[r.sourceId]?.client) === null}
          said={r.said}
          from={r.item.author === "shared" ? senders[key] : undefined}
          rowRef={refOf(key)}
          onOpen={open}
          onMenu={menu}
          onRestore={restore}
        />
      );
    },
    [rows, now, libs, sources.list, foldable, conns, opened, senders, boxes, selected, refOf, open, menu, restore],
  );
}
