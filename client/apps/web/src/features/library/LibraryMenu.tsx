import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { LateMenu } from "../../app/LateMenu.tsx";
import { lazy } from "../../app/lazy.ts";

const Items = lazy(() => import("./LibraryMenuItems.tsx").then((m) => ({ default: m.LibraryMenuItems })));

/** The library ⋯ menu: Pair a CLI, Settings, Admin, the sidebar, Theme and Keys. */
export function LibraryMenu() {
  return (
    <LateMenu label={S.library.more} menu={Items} wrapClass="menu-wrap">
      <Icon name="more" size={18} />
    </LateMenu>
  );
}
