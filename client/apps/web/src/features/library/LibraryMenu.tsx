import { useEffect, useState } from "react";
import { NO_FILTERS } from "@cadenza/app-state";
import { isAdmin } from "@cadenza/app-state/web";
import { APPEARANCES, FONT_PAIRS, SCHEMES, STYLES } from "@cadenza/tokens";
import type { UpdateCheck } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon, Menu, MenuItem } from "@cadenza/ui-web";
import { setKeysHelp } from "../../app/help.ts";
import { sidebarPref, updateCheckToldPref } from "../../app/prefs.ts";
import { useLook } from "../../theme/look.ts";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { SHARED_PATH } from "../sharing/path.ts";
import { useSources } from "../sources/useSources.ts";
import { ThemeMenu } from "./ThemeMenu.tsx";

/** What the Admin item says of the update check: a newer version, or once that the check is about to begin or needs an answer. */
function updateHint(c: UpdateCheck | undefined, told: boolean): string | undefined {
  if (c?.new_version) return `Version ${c.new_version} is out`;
  if (told) return undefined;
  if (c?.state === "ask") return "Update check: yes or no?";
  return c?.state === "on" && c.first_at ? "Update check begins soon" : undefined;
}

/** The library ⋯ menu: Pair a CLI, Settings, Admin, the sidebar, Theme and Keys. */
export function LibraryMenu() {
  const { client, sources, library } = useServices();
  const [theme, setTheme] = useState(false);
  const [admin, setAdmin] = useState(false);
  // Told to admins only, for the Admin item's hint.
  const [check, setCheck] = useState<UpdateCheck>();
  const told = updateCheckToldPref.use();
  const hint = updateHint(check, told);
  useEffect(() => {
    client.call("me").then(
      (me) => setAdmin(isAdmin(me)),
      () => setAdmin(false),
    );
  }, [client]);
  useEffect(() => {
    if (!admin) return;
    client.call("update-check").then(setCheck, () => undefined); // a server from before the check
  }, [client, admin]);
  const sidebar = sidebarPref.use();
  const look = useLook();
  const webSources = useSources().enabled;
  const onOpenChange = (open: boolean) => {
    if (open) return;
    setTheme(false);
    if (hint && !check?.new_version) updateCheckToldPref.set(true);
  };
  return (
    <Menu label={S.library.more} button={<Icon name="more" size={18} />} onOpenChange={onOpenChange}>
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
                hint={hint}
                onSelect={run(() => navigate(hint ? "/admin/server" : "/admin"))}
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
