import { useContext } from "react";
import { isOwn } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon, Menu, MenuItem } from "@cadenza/ui-web";
import { artifactAction, type ArtifactAction } from "../../app/actions.ts";
import { navigate, PathBase } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { useStar } from "./useLibrary.ts";

/**
 * A row's ⋯ menu (plan 5.2): Star, Share, Who can read, Copy id, and Rename
 * and Delete for your own artifacts. The artifact screen runs Share, Who can
 * read, Rename and Delete; the menu opens it with the action in the address.
 */
export function RowMenu({ item }: { item: LibraryItem }) {
  const { toaster } = useServices();
  const star = useStar();
  const own = isOwn(item);
  const base = useContext(PathBase);
  const go = (a: ArtifactAction) => navigate(base + artifactAction(item.id, a));
  const copy = () => {
    void navigator.clipboard?.writeText(item.id).then(
      () => toaster.show(S.toast.copied),
      () => toaster.show(item.id),
    );
  };
  return (
    <Menu label={S.library.rowMenu(item.title)} button={<Icon name="more" />} buttonClass="ibtn row-more" tabIndex={-1}>
      {(close) => {
        const run = (f: () => void) => () => {
          close();
          f();
        };
        return (
          <>
            {item.author !== "shared" && (
              <>
                <MenuItem hotkey="*" icon={<Icon name="star" size={15} />} onSelect={run(() => star(item))}>
                  {item.starred ? S.menu.unstar : S.menu.star}
                </MenuItem>
                <MenuItem hotkey="s" icon={<Icon name="send" size={15} />} onSelect={run(() => go("share"))}>
                  {S.menu.share}
                </MenuItem>
                <MenuItem hotkey="w" icon={<Icon name="lock" size={15} />} onSelect={run(() => go("access"))}>
                  {S.menu.whoCanRead}
                </MenuItem>
              </>
            )}
            <MenuItem hotkey="i" icon={<Icon name="copy" size={15} />} onSelect={run(copy)}>
              {S.menu.copyId}
            </MenuItem>
            {own && (
              <>
                <MenuItem hotkey="r" icon={<Icon name="pencil" size={15} />} onSelect={run(() => go("rename"))}>
                  {S.menu.rename}
                </MenuItem>
                <MenuItem hotkey="d" danger icon={<Icon name="archive" size={15} />} onSelect={run(() => go("delete"))}>
                  {S.menu.delete}
                </MenuItem>
              </>
            )}
          </>
        );
      }}
    </Menu>
  );
}
