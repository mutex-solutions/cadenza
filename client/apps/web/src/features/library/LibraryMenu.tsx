import { useEffect, useState } from "react";
import { isAdmin, NO_FILTERS } from "@cadenza/app-state";
import { APPEARANCES, FONT_PAIRS, SCHEMES, STYLES } from "@cadenza/tokens";
import { S } from "@cadenza/strings";
import { Icon, Menu, MenuItem } from "@cadenza/ui-web";
import { setKeysHelp } from "../../app/help.ts";
import { sidebarPref } from "../../app/prefs.ts";
import { useLook } from "../../theme/look.ts";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { SHARED_PATH } from "../sharing/path.ts";
import { useSources } from "../sources/useSources.ts";
import { ThemeMenu } from "./ThemeMenu.tsx";

/** The library ⋯ menu: Pair a CLI, Settings, Admin, the sidebar, Theme and Keys. */
export function LibraryMenu() {
  const { client, sources, library } = useServices();
  const [theme, setTheme] = useState(false);
  const [admin, setAdmin] = useState(false);
  // Told to admins only; the version is for the Admin item's hint.
  const [newVersion, setNewVersion] = useState<string>();
  useEffect(() => {
    client.call("me").then(
      (me) => setAdmin(isAdmin(me)),
      () => setAdmin(false),
    );
  }, [client]);
  useEffect(() => {
    if (!admin) return;
    client.call("update-check").then(
      (c) => setNewVersion(c.new_version),
      () => undefined, // a server from before the check
    );
  }, [client, admin]);
  const sidebar = sidebarPref.use();
  const look = useLook();
  const webSources = useSources().enabled;
  return (
    <Menu label={S.library.more} button={<Icon name="more" size={18} />} onOpenChange={(o) => !o && setTheme(false)}>
      {(close) => {
        const run = (f: () => void) => () => {
          close();
          f();
        };
        // "Cadenza · Geist · Light".
        const scheme = SCHEMES.find((x) => x.id === look.scheme);
        const dark = document.documentElement.getAttribute("data-mode") === "dark";
        const themeLine = [
          look.style === "terminal" ? (dark ? scheme?.dark.name : scheme?.light.name) : STYLES.find((x) => x.id === look.style)?.name,
          FONT_PAIRS.find((f) => f.id === look.font)?.name.split(" ")[0],
          APPEARANCES.find((a) => a.id === look.appearance)?.name,
        ]
          .filter(Boolean)
          .join(" · ");
        if (theme) return <ThemeMenu onBack={() => setTheme(false)} />;
        return (
          <>
            <MenuItem hotkey="p" icon={<Icon name="plus" size={15} />} onSelect={run(() => navigate("/settings/clients"))}>
              {S.menu.pair}
            </MenuItem>
            <MenuItem hotkey="h" icon={<Icon name="people" size={15} />} onSelect={run(() => navigate(SHARED_PATH))}>
              Shared with you
            </MenuItem>
            <MenuItem
              hotkey="v"
              icon={<Icon name="archive" size={15} />}
              onSelect={run(() => {
                library.setFilters({ ...NO_FILTERS, also: ["archived"] });
                navigate("/");
              })}
            >
              Archived
            </MenuItem>
            {webSources && (
              <MenuItem hotkey="s" icon={<Icon name="machine" size={15} />} onSelect={run(() => sources.setAdding(true))}>
                Add a source
              </MenuItem>
            )}
            <MenuItem hotkey="," icon={<Icon name="lines" size={15} />} onSelect={run(() => navigate("/settings"))}>
              {S.menu.settings}
            </MenuItem>
            {admin && (
              <MenuItem
                hotkey="a"
                icon={<Icon name="lock" size={15} />}
                hint={newVersion && `Version ${newVersion} is out`}
                onSelect={run(() => navigate(newVersion ? "/admin/server" : "/admin"))}
              >
                Admin
              </MenuItem>
            )}
            <MenuItem hotkey="k" icon={<Icon name="panel" size={15} />} onSelect={run(() => sidebarPref.set(!sidebar))}>
              {sidebar ? S.menu.hideSidebar : S.menu.showSidebar}
            </MenuItem>
            <MenuItem hotkey="t" icon={<Icon name="pencil" size={15} />} hint={themeLine} onSelect={() => setTheme(true)}>
              {S.menu.theme} ›
            </MenuItem>
            <MenuItem hotkey="?" icon={<Icon name="info" size={15} />} onSelect={run(() => setKeysHelp(true))}>
              {S.menu.keys}
            </MenuItem>
          </>
        );
      }}
    </Menu>
  );
}
