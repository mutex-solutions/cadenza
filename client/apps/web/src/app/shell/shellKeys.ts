/**
 * What the app's own keys do, after every screen had its turn: go to (g then a letter), back (u, backspace, esc),
 * open (o, enter), scroll (j k, ctrl D U, gg G), search, the command bar, the `?` list, undo and the sidebar.
 */
import { foundVersion, isOriginal } from "@cadenza/app-state";
import { isAdmin } from "@cadenza/app-state/web";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { SHARED_PATH } from "../../features/sharing/path.ts";
import { waitForField } from "../fieldKeys.ts";
import { setCommandBar, setKeysHelp } from "../help.ts";
import type { KeyHandlers } from "../keyHandlers.ts";
import { land, landUntil, LIBRARY_ROW } from "../land.ts";
import { sidebarPref } from "../prefs.ts";
import { canGoBack, foundPath, navigate } from "../router.tsx";
import { inKeyList } from "../keyList.ts";
import type { Services } from "../services.tsx";

/** What the keys need to know about the screen that is showing. */
export interface ShellScreen {
  /** A screen beside the sidebar. */
  reading: boolean;
  /** An editor: esc, u and backspace stay with it. */
  editing: boolean;
  rows: LibraryItem[];
  /** The artifact that is open, when it is one of this source's. */
  currentId: string | undefined;
}

/** The screen, and what the keys act through. */
export interface ShellKeysFor extends ShellScreen, Pick<Services, "toaster" | "library" | "recent" | "client"> {
  star(row: LibraryItem): void;
}

const LINE = 64;

// Where focus lands after a jump: the first that is on the page.
const TITLE = "#main h1[tabindex='-1']";
const SECTION = "#main [data-keylist] a[aria-current='page']";
const SECTIONS = "#main nav[data-keylist] a";

function focusSidebar(): void {
  const list = document.querySelector<HTMLElement>(".sidebar .row[tabindex='0']") ?? document.querySelector<HTMLElement>(".sidebar input");
  list?.focus();
}

function typing(t: EventTarget | null): t is HTMLElement {
  return t instanceof HTMLElement && (t.isContentEditable || t.matches("input, textarea, select"));
}

function scroller(top: () => number) {
  return () => window.scrollBy?.({ top: top(), behavior: "instant" });
}

/**
 * The row g n or g p moves to from the open artifact: the nearest one this way that opens here. A copy sent to
 * you opens at the source that holds it, so the keys pass over it.
 * @internal Exported for its tests.
 */
export function stepRow(rows: readonly LibraryItem[], currentId: string | undefined, d: 1 | -1): LibraryItem | undefined {
  const at = rows.findIndex((r) => r.id === currentId);
  if (at < 0) return undefined;
  for (let i = at + d; i >= 0 && i < rows.length; i += d) {
    const row = rows[i];
    if (row && (row.author !== "shared" || isOriginal(row))) return row;
  }
  return undefined;
}

// Back on the screen before, focus goes to the link that led here: the artifact's row, the section's cell.
function cameFrom(): string {
  const [link, path] = ["#main [data-keylist] a", CSS.escape(location.pathname)];
  // A row that a search found also names the version (foundPath).
  return `${link}[href="${path}"], ${link}[href^="${path}?"]`;
}

function go(to: string, ...then: string[]): void {
  navigate(to);
  land(...then);
}

/** One step out of this screen: what its back link does, or the library from an artifact. */
function leave(reading: boolean): boolean | void {
  const was = cameFrom();
  const bar = document.querySelector<HTMLElement>(".back-bar a.back");
  const before = location.pathname;
  if (bar) bar.click();
  else if (reading) navigate("/");
  else return false;
  const arrive = () => land(was, LIBRARY_ROW, SECTIONS);
  // A back link that uses the browser's Back leaves later: landing now would take a link on this screen.
  if (location.pathname === before) window.addEventListener("popstate", arrive, { once: true });
  else arrive();
}

/** o and enter open the link that has focus in a list. */
function openFocused(e: KeyboardEvent): boolean | void {
  const el = document.activeElement;
  if (!(el instanceof HTMLAnchorElement) || !inKeyList(el)) return false;
  // What was opened takes focus, so the next keys are for it.
  if (!el.target) land(TITLE);
  if (e.key === "Enter") return false;
  el.click();
}

function search(reading: boolean): void {
  if (reading && !sidebarPref.get()) {
    sidebarPref.set(true);
    const field = ".sidebar input[type=search]";
    const cancel = waitForField(field, () => cancelAnimationFrame(frame));
    const frame = requestAnimationFrame(() => {
      document.querySelector<HTMLInputElement>(field)?.focus();
      cancel();
    });
  } else {
    navigate("/");
    if (location.pathname !== "/") return;
    const field = ".lib-main input[type=search]";
    const cancel = waitForField(field, () => stop());
    const stop = landUntil([field], cancel);
  }
}

const SCROLL: KeyHandlers = {
  "scroll-down": scroller(() => LINE),
  "scroll-up": scroller(() => -LINE),
  "scroll-half-down": scroller(() => window.innerHeight / 2),
  "scroll-half-up": scroller(() => -window.innerHeight / 2),
  "scroll-top": () => window.scrollTo?.({ top: 0, behavior: "instant" }),
  "scroll-bottom": () => window.scrollTo?.({ top: document.documentElement.scrollHeight, behavior: "instant" }),
};

export function shellKeys({ reading, editing, rows, currentId, toaster, library, recent, client, star }: ShellKeysFor): KeyHandlers {
  const step = (d: 1 | -1) => {
    const next = stepRow(rows, currentId, d);
    if (!reading || !next) return false;
    navigate(foundPath(next.id, foundVersion(next)));
  };
  const toLibrary = (need: boolean, showRecent: boolean, ...then: string[]) => {
    navigate("/");
    recent.show(showRecent);
    if (!showRecent && library.getState().filters.need !== need) library.setFilters((x) => ({ ...x, need }));
    land(...then);
  };

  return {
    help: () => setKeysHelp(true),
    commands: () => {
      waitForField(".cmd-q", () => setCommandBar(false));
      setCommandBar(true);
    },
    undo: () => toaster.undo(),
    search: () => search(reading),
    back: (e) => {
      if (editing) return false;
      if (typing(e.target)) return e.target.blur();
      return leave(reading);
    },
    "go-back": () => {
      if (editing) return false;
      if (!canGoBack()) return leave(reading);
      const was = cameFrom();
      history.back();
      land(was, LIBRARY_ROW, SECTION, TITLE);
    },

    "go-library": () => toLibrary(false, false, LIBRARY_ROW),
    "go-inbox": () => toLibrary(true, false, LIBRARY_ROW, ".lib-main .chip.need"),
    "go-recent": () => toLibrary(false, true, ".lib-main .recent a.row", ".lib-main .recent-chip"),
    "go-shared": () => go(SHARED_PATH, "#main [data-keylist] a", TITLE),
    settings: () => go("/settings", SECTION, SECTIONS),
    "go-clients": () => go("/settings/clients", TITLE, SECTIONS),
    "go-admin": () => {
      // Members never see Admin: ask who this is before going there.
      client.call("me").then(
        (me) => (isAdmin(me) ? go("/admin", SECTION, SECTIONS) : toaster.show(S.keys.adminOnly)),
        () => toaster.show(S.keys.adminOnly),
      );
    },
    "artifact-next": () => step(1),
    "artifact-prev": () => step(-1),

    open: openFocused,
    star: () => {
      const cur = rows.find((r) => r.id === currentId);
      if (!reading || !cur || inKeyList() || document.activeElement?.closest(".sidebar")) return false;
      star(cur);
    },
    "sidebar-toggle": () => sidebarPref.set(!sidebarPref.get()),
    "sidebar-focus": () => {
      if (!reading) return false;
      sidebarPref.set(true);
      requestAnimationFrame(focusSidebar);
    },
    ...SCROLL,
  };
}
