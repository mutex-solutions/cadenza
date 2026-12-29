import * as Clipboard from "expo-clipboard";
import { S } from "@cadenza/strings";
import { accessLabel, isOriginal, isOwnArtifact, leaveWords, publishedHint, rowHoldsOnlyAQuestion } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { MenuSheet } from "../../ui/MenuSheet";
import { signOf } from "../../ui/signOf";

/** What a row's menu (long-press) does. */
export interface RowMenuActions {
  star: (item: LibraryItem, on: boolean) => void;
  copyLink: (item: LibraryItem) => void;
  access: (item: LibraryItem) => void;
  /** Share, where the source can share. */
  share?: (item: LibraryItem) => void;
  archive?: (item: LibraryItem) => void;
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
  const { actions } = props;
  const own = !!x && !shared && isOwnArtifact(x);
  return (
    <MenuSheet
      visible={x !== null}
      title={x?.title || "Untitled"}
      onClose={props.onClose}
      testID="row-menu"
      items={
        x
          ? [
              !shared &&
                actions.share &&
                (rowHoldsOnlyAQuestion(x)
                  ? S.menu.nothingToShare
                  : { icon: "share", testID: "row-share", label: "Share", run: () => actions.share?.(x) }),
              !shared && {
                icon: signOf(accessLabel(x)),
                label: S.menu.whoCanRead,
                hint: accessLabel(x) || undefined,
                run: () => actions.access(x),
              },
              !copied && {
                icon: "star",
                label: x.starred ? S.menu.unstar : S.menu.star,
                hint: x.starred ? "Remove from Starred" : "Keep it at the top",
                run: () => actions.star(x, !x.starred),
              },
              !shared && {
                icon: "link",
                testID: "row-copy-link",
                label: S.menu.copyLink,
                hint: S.menu.copyLinkHint,
                run: () => actions.copyLink(x),
              },
              !original && {
                icon: "copy",
                label: "Copy id for agents",
                said: "Copy id for agents",
                hint: `cadenza open ${x.id}`,
                run: () => void Clipboard.setStringAsync(`cadenza open ${x.id}`).then(() => actions.toast(S.toast.copied)),
              },
              original &&
                actions.leave && {
                  icon: "x",
                  danger: true,
                  testID: "row-leave",
                  label: leaveWords.action,
                  hint: "You can't open it any more",
                  run: () => actions.leave?.(x),
                },
              copied &&
                actions.report && {
                  icon: "flag",
                  danger: true,
                  testID: "row-report",
                  label: S.sharing.report,
                  hint: S.sharing.reportHint,
                  run: () => actions.report?.(x),
                },
              copied &&
                actions.removeReceived && {
                  icon: "x",
                  danger: true,
                  testID: "row-remove-received",
                  label: S.sharing.remove,
                  hint: S.sharing.removeHint,
                  run: () => actions.removeReceived?.(x),
                },
              !shared &&
                actions.archive && {
                  icon: "dl",
                  label: x.status === "archived" ? S.menu.restore : S.menu.archive,
                  run: () => actions.archive?.(x),
                },
              own && actions.rename && { icon: "pen", testID: "row-rename", label: "Rename", run: () => actions.rename?.(x) },
              own &&
                actions.publish && {
                  icon: "lock",
                  testID: "row-unpublish",
                  label: x.unpublished ? "Publish again" : "Unpublish",
                  hint: publishedHint(x.unpublished),
                  run: () => actions.publish?.(x, !!x.unpublished),
                },
              !shared &&
                actions.remove && { icon: "bin", danger: true, testID: "row-delete", label: "Delete", run: () => actions.remove?.(x) },
            ]
          : []
      }
    />
  );
}
