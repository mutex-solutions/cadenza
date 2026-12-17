import { useState } from "react";
import { S } from "@cadenza/strings";
import { Icon, Menu, MenuItem } from "@cadenza/ui-web";
import { setKeysHelp } from "../../app/help.ts";
import { sidebarPref } from "../../app/prefs.ts";
import { navigate } from "../../app/router.tsx";
import { SHARED_PATH } from "../sharing/routes.ts";
import { ThemeMenu } from "./ThemeMenu.tsx";

/**
 * The library ⋯ menu: Pair a machine, Settings, the sidebar, Theme (a
 * sub-page with Back) and Keys. The artifact's own ⋯ is about the artifact.
 */
export function LibraryMenu() {
  const [theme, setTheme] = useState(false);
  const sidebar = sidebarPref.use();
  return (
    <Menu label={S.library.more} button={<Icon name="more" size={18} />} onOpenChange={(o) => !o && setTheme(false)}>
      {(close) => {
        const run = (f: () => void) => () => {
          close();
          f();
        };
        if (theme) return <ThemeMenu onBack={() => setTheme(false)} />;
        return (
          <>
            <MenuItem hotkey="p" onSelect={run(() => navigate("/settings/machines"))}>
              {S.menu.pair}
            </MenuItem>
            <MenuItem hotkey="h" onSelect={run(() => navigate(SHARED_PATH))}>
              Shared with you
            </MenuItem>
            <MenuItem hotkey="," onSelect={run(() => navigate("/settings"))}>
              {S.menu.settings}
            </MenuItem>
            <MenuItem hotkey="k" onSelect={run(() => sidebarPref.set(!sidebar))}>
              {sidebar ? S.menu.hideSidebar : S.menu.showSidebar}
            </MenuItem>
            <MenuItem hotkey="t" onSelect={() => setTheme(true)}>
              {S.menu.theme} ›
            </MenuItem>
            <MenuItem hotkey="?" onSelect={run(() => setKeysHelp(true))}>
              {S.menu.keys}
            </MenuItem>
          </>
        );
      }}
    </Menu>
  );
}
