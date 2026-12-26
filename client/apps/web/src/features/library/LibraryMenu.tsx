import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { LateMenu, menuFile } from "../../app/LateMenu.tsx";

const Items = menuFile(() => import("./LibraryMenuItems.tsx").then((m) => ({ default: m.LibraryMenuItems })));

/** The library ⋯ menu: Pair a CLI, Settings, Admin, the sidebar, Theme and Keys. */
export function LibraryMenu() {
  return (
    <LateMenu label={S.library.more} menu={Items} wrapClass="menu-wrap">
      <Icon name="more" size={18} />
    </LateMenu>
  );
}
