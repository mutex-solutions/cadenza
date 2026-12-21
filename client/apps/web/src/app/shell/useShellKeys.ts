import type { LibraryItem } from "@cadenza/app-transport/api";
import { useStar } from "../../features/library/useLibrary.ts";
import { setKeysHelp } from "../help.ts";
import { useKeys } from "../keys.tsx";
import { sidebarPref } from "../prefs.ts";
import { artifactPath, navigate } from "../router.tsx";
import { useServices } from "../services.tsx";

function focusSidebar(): void {
  const list = document.querySelector<HTMLElement>(".sidebar .row[tabindex='0']") ?? document.querySelector<HTMLElement>(".sidebar input");
  list?.focus();
}

/**
 * The row j or k moves to from the open artifact: the nearest one this way that opens here. A row shared with
 * you opens at the source that holds it, so the keys pass over it.
 * @internal Exported for its tests.
 */
export function stepRow(rows: readonly LibraryItem[], currentId: string | undefined, d: 1 | -1): LibraryItem | undefined {
  const at = rows.findIndex((r) => r.id === currentId);
  if (at < 0) return undefined;
  for (let i = at + d; i >= 0 && i < rows.length; i += d) {
    if (rows[i]?.author !== "shared") return rows[i];
  }
  return undefined;
}

/**
 * Keys that work on every screen: ? keys, `,` Settings, ctrl Z
 * undo, shift L sidebar on/off, l to the sidebar, and while reading: j k
 * next or previous artifact, * star, esc back to the library.
 */
export function useShellKeys(reading: boolean, rows: LibraryItem[], currentId: string | undefined): void {
  const { toaster } = useServices();
  const star = useStar();
  const at = rows.findIndex((r) => r.id === currentId);
  const step = (d: 1 | -1) => {
    const next = stepRow(rows, currentId, d);
    if (!reading || !next) return false;
    navigate(artifactPath(next.id));
  };
  useKeys({
    help: () => setKeysHelp(true),
    settings: () => navigate("/settings"),
    undo: () => toaster.undo(),
    "sidebar-toggle": () => sidebarPref.set(!sidebarPref.get()),
    "sidebar-focus": () => {
      if (!reading) return false;
      sidebarPref.set(true);
      requestAnimationFrame(focusSidebar);
    },
    "artifact-next": () => step(1),
    "artifact-prev": () => step(-1),
    search: () => {
      if (!reading || sidebarPref.get()) return false;
      sidebarPref.set(true);
      requestAnimationFrame(() => document.querySelector<HTMLInputElement>(".sidebar input[type=search]")?.focus());
    },
    star: (e) => {
      const cur = rows[at];
      const inSidebar = (el: Element | null) => !!(el && el.closest(".sidebar, .lib-list"));
      const target = e.target instanceof Element ? e.target : null;
      const active = document.activeElement instanceof Element ? document.activeElement : null;
      if (!reading || !cur || inSidebar(target) || inSidebar(active)) return false;
      star(cur);
    },
    back: () => {
      if (!reading) return false;
      navigate("/");
    },
  });
}
