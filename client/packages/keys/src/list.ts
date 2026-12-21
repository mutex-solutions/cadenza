/**
 * The one list of keys: it runs the actions, renders the `?` list and the command bar, and decides what the
 * single-key switch turns off.
 */
import { isVimKey, parseSequence, showKeys } from "./combo.ts";

export type KeyGroup =
  | "Anywhere"
  | "Go to"
  | "Library and lists"
  | "Artifact"
  | "When an agent asks"
  | "Settings, Clients and Admin"
  | "Menus and dialogs";

const KEY_GROUPS: readonly KeyGroup[] = [
  "Anywhere",
  "Go to",
  "Library and lists",
  "Artifact",
  "When an agent asks",
  "Settings, Clients and Admin",
  "Menus and dialogs",
];

/** Where an action shows in the `?` list. Actions with the same group and label share one row (j and k). */
export interface KeyHelp {
  group: KeyGroup;
  label: string;
  /** Only for a row that explains keys the browser or a control handles itself (tab, space). */
  keys?: readonly string[];
}

export interface KeyEntry {
  id: string;
  /** What runs it: "/", "ctrl K", "shift G", "g then i" (one key after the other). Empty for a row that only explains. */
  combos: readonly string[];
  /** Its rows in the `?` list, one per screen it works on. */
  help?: KeyHelp | readonly KeyHelp[];
  /** Its name in the command bar. */
  command?: string;
}

/** One row of the `?` list as shown. */
export interface HelpRow {
  keys: string[];
  label: string;
}

const row =
  (group: KeyGroup) =>
  (label: string, keys?: readonly string[]): KeyHelp =>
    keys ? { group, label, keys } : { group, label };
const any = row("Anywhere");
const goTo = row("Go to");
const lists = row("Library and lists");
const art = row("Artifact");
const asks = row("When an agent asks");
const sets = row("Settings, Clients and Admin");
const menus = row("Menus and dialogs");

const MOVE = [lists("Move in the list"), sets("Move between sections")];
const ENDS = [lists("First or last"), sets("First or last section")];
const PAGE = lists("Ten at a time");
const ARTIFACTS = goTo("Next or previous artifact");
const SECTIONS = art("Next or previous section");
const VERSIONS = art("Previous or next version");

export const KEY_LIST = [
  { id: "search", combos: ["/", "ctrl K"], help: any("Find an artifact") },
  { id: "commands", combos: [":", "ctrl ;"], help: any("Command bar: every action by name") },
  { id: "help", combos: ["?"], help: any("This list"), command: "Show the keys" },
  {
    id: "back",
    combos: ["esc"],
    help: [any("Close, clear, leave a field, or go back one step"), menus("Close; focus goes back where it was")],
  },
  { id: "go-back", combos: ["u", "backspace"], help: any("Back to where you were"), command: "Go back" },
  { id: "undo", combos: ["ctrl Z"], help: any("Undo the last action"), command: "Undo the last action" },
  { id: "areas", combos: [], help: any("Next area: search, filters, list, artifact", ["tab"]) },

  { id: "go-library", combos: ["g then l"], help: goTo("Library"), command: "Go to the library" },
  { id: "go-inbox", combos: ["g then i"], help: goTo("Needs you"), command: "Go to Needs you" },
  { id: "go-recent", combos: ["g then r"], help: goTo("Recently viewed"), command: "Go to Recently viewed" },
  { id: "go-shared", combos: ["g then h"], help: goTo("Shared with you"), command: "Go to Shared with you" },
  { id: "settings", combos: ["g then s", ","], help: goTo("Settings"), command: "Go to Settings" },
  { id: "go-clients", combos: ["g then c"], help: goTo("Clients"), command: "Go to Clients" },
  { id: "go-admin", combos: ["g then a"], help: goTo("Admin"), command: "Go to Admin" },
  { id: "artifact-next", combos: ["g then n"], help: ARTIFACTS, command: "Next artifact" },
  { id: "artifact-prev", combos: ["g then p"], help: ARTIFACTS, command: "Previous artifact" },

  { id: "list-next", combos: ["j", "↓"], help: MOVE },
  { id: "list-prev", combos: ["k", "↑"], help: MOVE },
  { id: "list-first", combos: ["g then g", "home"], help: ENDS },
  { id: "list-last", combos: ["shift G", "end"], help: ENDS },
  { id: "list-page-down", combos: ["control D", "pgdn"], help: PAGE },
  { id: "list-page-up", combos: ["control U", "pgup"], help: PAGE },
  { id: "open", combos: ["o", "enter"], help: [lists("Open it"), sets("Open the section")] },
  { id: "star", combos: ["s", "*"], help: [lists("Star or unstar"), art("Star or unstar")], command: "Star or unstar" },
  { id: "menu", combos: ["."], help: [lists("The row's menu, then a letter"), art("Menu, then a letter")] },
  { id: "filters", combos: ["f"], help: lists("Filters, then ← →"), command: "Filters" },
  { id: "sidebar-toggle", combos: ["shift L"], help: lists("Show or hide the sidebar"), command: "Show or hide the sidebar" },
  { id: "sidebar-focus", combos: ["shift H"], help: lists("Go to the sidebar"), command: "Go to the sidebar" },

  { id: "scroll-down", combos: ["j"], help: art("Scroll") },
  { id: "scroll-up", combos: ["k"], help: art("Scroll") },
  { id: "scroll-half-down", combos: ["control D"], help: art("Half a page") },
  { id: "scroll-half-up", combos: ["control U"], help: art("Half a page") },
  { id: "scroll-page", combos: [], help: art("A page down (shift space, pgup: up)", ["space", "pgdn"]) },
  { id: "scroll-top", combos: ["g then g"], help: art("Top or bottom") },
  { id: "scroll-bottom", combos: ["shift G"], help: art("Top or bottom") },
  { id: "section-next", combos: ["] then ]", "shift J"], help: SECTIONS, command: "Next section" },
  { id: "section-prev", combos: ["[ then [", "shift K"], help: SECTIONS, command: "Previous section" },
  { id: "versions", combos: ["v"], help: art("Versions, then ← →"), command: "Go to the versions" },
  { id: "round-prev", combos: ["h"], help: VERSIONS, command: "Previous version" },
  { id: "round-next", combos: ["l"], help: VERSIONS, command: "Next version" },
  { id: "comment", combos: ["c"], help: [art("Comment"), asks("Ask for changes")], command: "Comment" },
  { id: "share", combos: ["shift S"], help: art("Share"), command: "Share" },
  { id: "copy-link", combos: ["y"], help: art("Copy link"), command: "Copy link" },
  { id: "copy-id", combos: ["i"], help: art("Copy id for agents"), command: "Copy id for agents" },
  { id: "who-can-read", combos: ["w"], help: art("Who can read this"), command: "Who can read this" },
  { id: "edit", combos: ["e"], help: art("Edit your canvas"), command: "Edit" },
  { id: "export", combos: ["x"], help: art("Export"), command: "Export" },
  { id: "delete", combos: ["d"], help: art("Delete"), command: "Delete" },

  { id: "request", combos: ["r"], help: asks("Reply: go to the request, then the next one"), command: "Go to the request" },
  {
    id: "pick",
    combos: ["1", "2", "3", "4", "5", "6", "7", "8", "9"],
    help: asks("Pick an answer (or ← → in the answers)", ["1–9"]),
  },
  { id: "send", combos: [], help: asks("Send the answer", ["enter"]) },
  { id: "approve", combos: ["a"], help: asks("Approve, allow, or go to the answers") },
  { id: "deny", combos: ["n"], help: asks("Don't allow") },
  { id: "send-note", combos: ["ctrl enter"], help: asks("Send a comment or note") },

  { id: "menu-move", combos: [], help: menus("Move in a menu", ["↑", "↓"]) },
  { id: "menu-letter", combos: [], help: menus("Run the menu item that shows it", ["a letter"]) },
  { id: "dialog-tab", combos: [], help: menus("Next field or button", ["tab"]) },
] as const satisfies readonly KeyEntry[];

export type KeyId = (typeof KEY_LIST)[number]["id"];

const ENTRIES: readonly KeyEntry[] = KEY_LIST;

function helpOf(k: KeyEntry): readonly KeyHelp[] {
  if (!k.help) return [];
  return "group" in k.help ? [k.help] : k.help;
}

/** Keys of the actions sharing a row, first keys first: j k, then ↓ ↑. */
function zip(lists: string[][]): string[] {
  const out: string[] = [];
  for (let i = 0; lists.some((l) => i < l.length); i++) for (const l of lists) if (i < l.length) out.push(l[i] as string);
  return out;
}

/** The combos that work: all of them, or with single keys off the ones that aren't vim keys. */
function live(combos: readonly string[], singleKeys: boolean): readonly string[] {
  return singleKeys ? combos : combos.filter((c) => !isVimKey(parseSequence(c)));
}

/**
 * The `?` list: each group with its rows, in order. A row's keys come from the combos of its actions; with single
 * keys off, only the keys that still work, and no row for an action left without one.
 */
export function helpRows(singleKeys = true): { group: KeyGroup; rows: HelpRow[] }[] {
  const groups = KEY_GROUPS.map((group) => {
    const rows = new Map<string, string[][]>();
    for (const k of ENTRIES)
      for (const h of helpOf(k)) {
        const on = live(k.combos, singleKeys);
        if (h.group !== group || (k.combos.length && !on.length)) continue;
        const keys = rows.get(h.label) ?? [];
        keys.push([...(h.keys ?? on.map(showKeys))]);
        rows.set(h.label, keys);
      }
    return { group, rows: [...rows].map(([label, keys]) => ({ label, keys: zip(keys) })) };
  });
  return groups.filter((g) => g.rows.length);
}

/** One line of the command bar. */
export interface Command {
  id: KeyId;
  label: string;
  keys: string[];
}

/** The actions the command bar lists, in key-list order, each with the keys that work. */
export function commands(singleKeys = true): Command[] {
  return KEY_LIST.flatMap((k) => ("command" in k ? [{ id: k.id, label: k.command, keys: live(k.combos, singleKeys).map(showKeys) }] : []));
}
