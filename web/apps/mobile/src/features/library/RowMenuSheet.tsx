import * as Clipboard from "expo-clipboard";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/** What a row's menu (long-press) does. */
export interface RowMenuActions {
  star: (item: LibraryItem, on: boolean) => void;
  share: (item: LibraryItem) => void;
  access: (item: LibraryItem) => void;
  toast: (text: string) => void;
}

/** A row's menu (long-press, plan §5.3): Star, Share, Who can read, Copy id. */
export function RowMenuSheet(props: { item: LibraryItem | null; actions: RowMenuActions; onClose: () => void }) {
  const x = props.item;
  const shared = x?.author === "shared";
  const run = (f: () => void) => () => {
    props.onClose();
    f();
  };
  return (
    <Sheet visible={x !== null} title={x?.title || "Untitled"} onClose={props.onClose} testID="row-menu">
      {x ? (
        <>
          {!shared && (
            <>
              <SheetItem label={x.starred ? "Unstar" : "Star"} onPress={run(() => props.actions.star(x, !x.starred))} />
              <SheetItem label="Share…" onPress={run(() => props.actions.share(x))} />
              <SheetItem label="Who can read" onPress={run(() => props.actions.access(x))} />
            </>
          )}
          <SheetItem
            label="Copy id"
            hint={`cadenza open ${x.id}`}
            onPress={run(() => {
              void Clipboard.setStringAsync(`cadenza open ${x.id}`).then(() => props.actions.toast("Copied"));
            })}
          />
        </>
      ) : null}
    </Sheet>
  );
}
