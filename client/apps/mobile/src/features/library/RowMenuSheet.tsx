import * as Clipboard from "expo-clipboard";
import { S } from "@cadenza/strings";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { CellGroup } from "../../ui/CellGroup";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/** What a row's menu (long-press) does. */
export interface RowMenuActions {
  star: (item: LibraryItem, on: boolean) => void;
  copyLink: (item: LibraryItem) => void;
  access: (item: LibraryItem) => void;
  /** Share (UP-11), where the source can share. */
  share?: (item: LibraryItem) => void;
  toast: (text: string) => void;
}

/**
 * A row's menu (long-press, the mock's quick actions): Share, Who can read,
 * Star, Copy link, Copy id, each with its icon. A copy shared with you shows
 * only Copy id: it is someone else's artifact.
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
        <CellGroup>
          {!shared && props.actions.share ? (
            <SheetItem icon="share" testID="row-share" label="Share" onPress={run(() => props.actions.share?.(x))} />
          ) : null}
          {!shared ? <SheetItem icon="lock" label="Who can read this" onPress={run(() => props.actions.access(x))} /> : null}
          {!shared ? (
            <SheetItem
              icon="star"
              label={x.starred ? S.menu.unstar : S.menu.star}
              hint={x.starred ? "Remove from Starred" : "Keep it at the top"}
              onPress={run(() => props.actions.star(x, !x.starred))}
            />
          ) : null}
          {!shared ? (
            <SheetItem icon="globe" testID="row-copy-link" label={S.menu.copyLink} onPress={run(() => props.actions.copyLink(x))} />
          ) : null}
          <SheetItem
            icon="copy"
            label="Copy id for agents"
            hint={`cadenza open ${x.id}`}
            onPress={run(() => {
              void Clipboard.setStringAsync(`cadenza open ${x.id}`).then(() => props.actions.toast(S.toast.copied));
            })}
          />
        </CellGroup>
      ) : null}
    </Sheet>
  );
}
