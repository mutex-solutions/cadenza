import * as Clipboard from "expo-clipboard";
import { S } from "@cadenza/strings";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/** What a row's menu (long-press) does. */
export interface RowMenuActions {
  star: (item: LibraryItem, on: boolean) => void;
  copyLink: (item: LibraryItem) => void;
  access: (item: LibraryItem) => void;
  toast: (text: string) => void;
}

/**
 * A row's menu (long-press, plan §5.3): Star, Copy link, Who can read, Copy id.
 * A copy shared with you shows only Copy id: it is someone else's artifact.
 */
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
              <SheetItem label={x.starred ? S.menu.unstar : S.menu.star} onPress={run(() => props.actions.star(x, !x.starred))} />
              <SheetItem testID="row-copy-link" label={S.menu.copyLink} onPress={run(() => props.actions.copyLink(x))} />
              <SheetItem label={S.menu.whoCanRead} onPress={run(() => props.actions.access(x))} />
            </>
          )}
          <SheetItem
            label={S.menu.copyId}
            hint={`cadenza open ${x.id}`}
            onPress={run(() => {
              void Clipboard.setStringAsync(`cadenza open ${x.id}`).then(() => props.actions.toast(S.toast.copied));
            })}
          />
        </>
      ) : null}
    </Sheet>
  );
}
