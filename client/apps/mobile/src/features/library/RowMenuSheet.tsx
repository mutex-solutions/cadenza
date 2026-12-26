import * as Clipboard from "expo-clipboard";
import { S } from "@cadenza/strings";
import { accessLabel, isOriginal, isOwnArtifact, leaveWords, rowHoldsOnlyAQuestion } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/** What a row's menu (long-press) does. */
export interface RowMenuActions {
  star: (item: LibraryItem, on: boolean) => void;
  copyLink: (item: LibraryItem) => void;
  access: (item: LibraryItem) => void;
  /** Share, where the source can share. */
  share?: (item: LibraryItem) => void;
  /** Rename one of your uploads or canvases. */
  rename?: (item: LibraryItem) => void;
  /** Unpublish one of your uploads or canvases, or publish it again. */
  publish?: (item: LibraryItem, on: boolean) => void;
  /** Delete it, yours or an agent's, after a prompt. */
  remove?: (item: LibraryItem) => void;
  /** Report a copy someone sent you to the server's admins. */
  report?: (item: LibraryItem) => void;
  /** Take a copy someone sent you out of your library; absent on a server that can't. */
  removeReceived?: (item: LibraryItem) => void;
  /** Leave somebody else's artifact, after a prompt. */
  leave?: (item: LibraryItem) => void;
  toast: (text: string) => void;
}

/**
 * A row's menu (long-press). A copy shared with you shows only Copy id, Report and Remove from my library: it is someone else's artifact.
 * Somebody else's artifact itself you can star and leave; what only its owner does isn't offered.
 * One that only holds a question has no Share: there is nothing to share yet.
 */
export function RowMenuSheet(props: { item: LibraryItem | null; actions: RowMenuActions; onClose: () => void }) {
  const x = props.item;
  const original = !!x && isOriginal(x);
  const copied = x?.author === "shared" && !original;
  const shared = copied || original;
  const run = (f: () => void) => () => {
    props.onClose();
    f();
  };
  return (
    <Sheet visible={x !== null} title={x?.title || "Untitled"} onClose={props.onClose} testID="row-menu">
      {x ? (
        <CellGroup>
          {!shared && props.actions.share ? (
            rowHoldsOnlyAQuestion(x) ? (
              <Cell title={S.menu.nothingToShare} />
            ) : (
              <SheetItem icon="share" testID="row-share" label="Share" onPress={run(() => props.actions.share?.(x))} />
            )
          ) : null}
          {!shared ? (
            <SheetItem
              icon="lock"
              label={S.menu.whoCanRead}
              hint={accessLabel(x, "agents") || undefined}
              onPress={run(() => props.actions.access(x))}
            />
          ) : null}
          {!copied ? (
            <SheetItem
              icon="star"
              label={x.starred ? S.menu.unstar : S.menu.star}
              hint={x.starred ? "Remove from Starred" : "Keep it at the top"}
              onPress={run(() => props.actions.star(x, !x.starred))}
            />
          ) : null}
          {!shared ? (
            <SheetItem
              icon="link"
              testID="row-copy-link"
              label={S.menu.copyLink}
              hint={S.menu.copyLinkHint}
              onPress={run(() => props.actions.copyLink(x))}
            />
          ) : null}
          {!original ? (
            <SheetItem
              icon="copy"
              label="Copy id for agents"
              hint={`cadenza open ${x.id}`}
              onPress={run(() => {
                void Clipboard.setStringAsync(`cadenza open ${x.id}`).then(() => props.actions.toast(S.toast.copied));
              })}
            />
          ) : null}
          {original && props.actions.leave ? (
            <SheetItem
              icon="x"
              danger
              testID="row-leave"
              label={leaveWords.action}
              hint="You can't open it any more"
              onPress={run(() => props.actions.leave?.(x))}
            />
          ) : null}
          {copied && props.actions.report ? (
            <SheetItem
              icon="flag"
              danger
              testID="row-report"
              label={S.sharing.report}
              hint={S.sharing.reportHint}
              onPress={run(() => props.actions.report?.(x))}
            />
          ) : null}
          {copied && props.actions.removeReceived ? (
            <SheetItem
              icon="x"
              danger
              testID="row-remove-received"
              label={S.sharing.remove}
              hint={S.sharing.removeHint}
              onPress={run(() => props.actions.removeReceived?.(x))}
            />
          ) : null}
          {!shared && props.actions.rename && isOwnArtifact(x) ? (
            <SheetItem icon="pen" testID="row-rename" label="Rename" onPress={run(() => props.actions.rename?.(x))} />
          ) : null}
          {!shared && props.actions.publish && isOwnArtifact(x) ? (
            <SheetItem
              icon="lock"
              testID="row-unpublish"
              label={x.unpublished ? "Publish again" : "Unpublish"}
              hint={x.unpublished ? "Agents you allowed can read it again" : "Agents see nothing until you publish again"}
              onPress={run(() => props.actions.publish?.(x, !!x.unpublished))}
            />
          ) : null}
          {!shared && props.actions.remove ? (
            <SheetItem icon="bin" danger testID="row-delete" label="Delete" onPress={run(() => props.actions.remove?.(x))} />
          ) : null}
        </CellGroup>
      ) : null}
    </Sheet>
  );
}
