// What a row's ⋯ menu offers. The artifact screen runs Share, Who can read, Rename and Delete; the menu opens it with
// the action in the address.
import { useContext } from "react";
import { isOwn, rowHoldsOnlyAQuestion } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon, MenuItem } from "@cadenza/ui-web";
import { artifactAction, type ArtifactAction } from "../../app/actions.ts";
import { copyText } from "../../app/clipboard.ts";
import { navigate, PathBase } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { reportPath } from "../sharing/path.ts";
import { useRemoveReceived } from "../sharing/useRemoveReceived.ts";
import { rowLink } from "./rowLink.ts";
import { useArchive } from "./useArchive.ts";
import { useStar } from "./useLibrary.ts";

export function RowMenuItems({ item, close }: { item: LibraryItem; close: () => void }) {
  const { toaster, source } = useServices();
  const star = useStar();
  const archive = useArchive(item.id);
  const own = isOwn(item);
  const removeReceived = useRemoveReceived(item.author === "shared");
  const base = useContext(PathBase);
  const go = (a: ArtifactAction) => navigate(base + artifactAction(item.id, a));
  const copy = () => {
    void copyText(item.id).then((ok) => toaster.show(ok ? S.toast.copied : item.id));
  };
  const copyLink = () => {
    void copyText(rowLink(item.id, source?.url)).then((ok) => toaster.show(ok ? S.toast.linkCopied : S.toast.copyBlocked));
  };
  const archived = item.status === "archived";
  const run = (f: () => void) => () => {
    close();
    f();
  };
  return (
    <>
      {/* On a phone the sheet covers the row it is for. */}
      <p className="lbl row-title" aria-hidden="true">
        {item.title}
      </p>
      {item.author !== "shared" && (
        <>
          <MenuItem hotkey="s" icon={<Icon name="star" size={15} />} onSelect={run(() => star(item))}>
            {item.starred ? S.menu.unstar : S.menu.star}
          </MenuItem>
          {rowHoldsOnlyAQuestion(item) ? (
            <p className="lbl">{S.menu.nothingToShare}</p>
          ) : (
            <MenuItem hotkey="S" icon={<Icon name="send" size={15} />} onSelect={run(() => go("share"))}>
              {S.menu.share}
            </MenuItem>
          )}
          <MenuItem hotkey="w" icon={<Icon name="lock" size={15} />} onSelect={run(() => go("access"))}>
            {S.menu.whoCanRead}
          </MenuItem>
        </>
      )}
      <MenuItem hotkey="y" icon={<Icon name="link" size={15} />} onSelect={run(copyLink)}>
        {S.menu.copyLink}
      </MenuItem>
      <MenuItem hotkey="i" icon={<Icon name="copy" size={15} />} onSelect={run(copy)}>
        {S.menu.copyId}
      </MenuItem>
      {item.author !== "shared" && (
        <MenuItem icon={<Icon name="archive" size={15} />} onSelect={run(() => archive(!archived))}>
          {archived ? S.menu.restore : S.menu.archive}
        </MenuItem>
      )}
      {item.author === "shared" && !source && (
        <MenuItem danger icon={<Icon name="flag" size={15} />} onSelect={run(() => navigate(reportPath(item.id)))}>
          {S.sharing.report}
        </MenuItem>
      )}
      {removeReceived && (
        <MenuItem danger icon={<Icon name="close" size={15} />} onSelect={run(() => void removeReceived(item))}>
          {S.sharing.remove}
        </MenuItem>
      )}
      {own && (
        <>
          <MenuItem hotkey="r" icon={<Icon name="pencil" size={15} />} onSelect={run(() => go("rename"))}>
            {S.menu.rename}
          </MenuItem>
          <MenuItem hotkey="d" danger icon={<Icon name="bin" size={15} />} onSelect={run(() => go("delete"))}>
            {S.menu.delete}
          </MenuItem>
        </>
      )}
    </>
  );
}
