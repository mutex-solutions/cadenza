import { memo, type ComponentRef, type Ref } from "react";
import type { View } from "react-native";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { ItemRow } from "./ItemRow";
import { sameRow } from "./sameRow";
import type { ThumbKeeper } from "./Thumb";

type OnRow = (sourceId: string, item: LibraryItem) => void;

interface Props {
  item: LibraryItem;
  sourceId: string;
  sourceName?: string;
  /** A namesake’s address needs its own line: other details can disappear at large text sizes. */
  sourceLine?: string;
  from?: string;
  selected: boolean;
  newLabel: string;
  done?: boolean;
  said?: string;
  plain?: boolean;
  first: boolean;
  last: boolean;
  now: number;
  thumbs?: ThumbKeeper;
  /** Set on the row Back returns a screen reader to. */
  rowRef?: Ref<ComponentRef<typeof View>>;
  onOpen: OnRow;
  onMenu: OnRow;
  onRestore: OnRow;
}

function sameProps({ item: was, ...a }: Props, { item: is, ...b }: Props): boolean {
  return (Object.keys(b) as (keyof typeof b)[]).every((k) => a[k] === b[k]) && sameRow(was, is);
}

/**
 * An ItemRow of the library list. Its props are plain values and handlers that never change, so scrolling, a reload
 * or a redraw of the screen draws only the rows that changed. With `now`, every row takes its newest picture link once
 * a minute, long before the one it has runs out.
 */
export const LibraryItemRow = memo(function LibraryItemRow(props: Props) {
  const { sourceId, first, last, onOpen, onMenu, onRestore, ...row } = props;
  return (
    <ItemRow
      {...row}
      place={{ first, last }}
      onOpen={(it) => onOpen(sourceId, it)}
      onMenu={(it) => onMenu(sourceId, it)}
      onRestore={(it) => onRestore(sourceId, it)}
    />
  );
}, sameProps);
