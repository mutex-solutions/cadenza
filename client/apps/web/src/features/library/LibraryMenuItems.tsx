import { useFeature } from "../../app/useFeature.ts";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import { NO_FILTERS } from "@cadenza/app-state";
import { isAdmin, updateCheckHint } from "@cadenza/app-state/web";
import { APPEARANCES, FONT_PAIRS, SCHEMES, STYLES } from "@cadenza/tokens";
import { S } from "@cadenza/strings";
import { Icon, MenuItem, MenuPopup, type MenuParts } from "@cadenza/ui-web";
import { setKeysHelp } from "../../app/help.ts";
import { sidebarPref, updateCheckToldPref } from "../../app/prefs.ts";
import { useLook } from "../../theme/look.ts";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { useSession } from "../../app/session.tsx";
import { useUpdateCheck } from "../../app/useUpdateCheck.ts";
import { SHARED_PATH } from "../sharing/path.ts";
import { useSources } from "../sources/useSources.ts";
import { ThemeMenu } from "./ThemeMenu.tsx";

/** What the library ⋯ menu offers. */
export function LibraryMenuItems(menu: MenuParts) {
  const templates = useFeature("templates", menu.open);
  const { client, sources, library } = useServices();
  const [theme, setTheme] = useState(false);
  const { role } = useSession();
  const [fallback, setFallback] = useState<boolean>();
  const pending = useRef(false);
  const admin = role === undefined ? fallback : isAdmin({ role });
  // Told to admins only, for the Admin item's hint.
  const { check } = useUpdateCheck(!!admin && menu.open);
  const told = updateCheckToldPref.use();
  const hint = updateCheckHint(check, told);
  useEffect(() => {
    if (!menu.open || admin !== undefined || pending.current) return;
    pending.current = true;
    client.call("me").then(
      (me) => {
        pending.current = false;
        setFallback(isAdmin(me));
      },
      () => {
        pending.current = false; // Unknown, not a member. Ask again on the next open.
      },
    );
  }, [client, menu.open, admin]);
  const sidebar = sidebarPref.use();
  const look = useLook();
  const webSources = useSources().enabled;
  const closed = useEffectEvent(() => {
    setTheme(false);
    if (hint && !check?.new_version) updateCheckToldPref.set(true);
  });
  const { open } = menu;
  useEffect(() => {
    if (!open) return;
    return () => closed();
  }, [open]);
  return (
    <MenuPopup {...menu}>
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
            {templates && (
              <MenuItem icon={<Icon name="grid" size={15} />} onSelect={run(() => navigate("/templates"))}>
                Templates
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
    </MenuPopup>
  );
}
