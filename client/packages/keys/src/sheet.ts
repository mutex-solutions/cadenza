/**
 * The words for the keys: the rows of the `?` list and the names in the command bar. The keys they show are read
 * from the one key list, so what is shown is what runs.
 */
import { isVimKey, parseSequence, showKeys } from "./combo.ts";
import { KEYS, type KeyId } from "./list.ts";

type KeyGroup =
  "Anywhere" | "Go to" | "Library and lists" | "Artifact" | "When an agent asks" | "Settings, Clients and Admin" | "Menus and dialogs";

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
interface KeyHelp {
  group: KeyGroup;
  label: string;
  /** Only for a row that explains keys the browser or a control handles itself (tab, space). */
  keys?: readonly string[];
}

/** @internal Exported for its tests. */
export interface KeyWords {
  /** Its rows in the `?` list, one per screen it works on. */
  help: KeyHelp | readonly KeyHelp[];
  /** Its name in the command bar. */
  command?: string;
}

/** One row of the `?` list as shown. */
interface HelpRow {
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
const QUESTIONS = asks("Next or previous open question");
const VERSIONS = art("Previous or next version");
const PAGES = art("Previous or next page");

/**
 * Every action's words, in the order they are shown. An entry that is no action only explains keys the browser or a
 * control handles itself.
 *
 * @internal Exported for its tests.
 */
export const WORDS = {
  search: { help: any("Find an artifact") },
  commands: { help: any("Command bar: every action by name") },
  help: { help: any("This list"), command: "Show the keys" },
  back: { help: [any("Close, clear, leave a field, or go back one step"), menus("Close; focus goes back where it was")] },
  "go-back": { help: any("Back to where you were"), command: "Go back" },
  undo: { help: any("Undo the last action"), command: "Undo the last action" },
  areas: { help: any("Next area: search, filters, list, artifact", ["tab"]) },

  "go-library": { help: goTo("Library"), command: "Go to the library" },
  "go-inbox": { help: goTo("Needs you"), command: "Go to Needs you" },
  "go-recent": { help: goTo("Recently viewed"), command: "Go to Recently viewed" },
  "go-shared": { help: goTo("Shared with you"), command: "Go to Shared with you" },
  settings: { help: goTo("Settings"), command: "Go to Settings" },
  "go-clients": { help: goTo("Clients"), command: "Go to Clients" },
  "go-admin": { help: goTo("Admin"), command: "Go to Admin" },
  "artifact-next": { help: ARTIFACTS, command: "Next artifact" },
  "artifact-prev": { help: ARTIFACTS, command: "Previous artifact" },

  "list-next": { help: MOVE },
  "list-prev": { help: MOVE },
  "list-first": { help: ENDS },
  "list-last": { help: ENDS },
  "list-page-down": { help: PAGE },
  "list-page-up": { help: PAGE },
  open: { help: [lists("Open it"), sets("Open the section")] },
  star: { help: [lists("Star or unstar"), art("Star or unstar")], command: "Star or unstar" },
  menu: { help: [lists("The row's menu, then a letter"), art("Menu, then a letter")] },
  filters: { help: lists("Filters, then ↑ ↓"), command: "Filters" },
  "sidebar-toggle": { help: lists("Show or hide the sidebar"), command: "Show or hide the sidebar" },
  "sidebar-focus": { help: lists("Go to the sidebar"), command: "Go to the sidebar" },

  "scroll-down": { help: art("Scroll") },
  "scroll-up": { help: art("Scroll") },
  "scroll-half-down": { help: art("Half a page") },
  "scroll-half-up": { help: art("Half a page") },
  "scroll-page": { help: art("A page down (shift space, pgup: up)", ["space", "pgdn"]) },
  "scroll-top": { help: art("Top or bottom") },
  "scroll-bottom": { help: art("Top or bottom") },
  "section-next": { help: SECTIONS, command: "Next section" },
  "section-prev": { help: SECTIONS, command: "Previous section" },
  versions: { help: art("Versions, then ← →"), command: "Go to the versions" },
  "round-prev": { help: VERSIONS, command: "Previous version" },
  "round-next": { help: VERSIONS, command: "Next version" },
  "page-prev": { help: PAGES, command: "Previous page" },
  "page-next": { help: PAGES, command: "Next page" },
  contents: { help: art("Contents of a post with pages"), command: "Contents" },
  comment: { help: [art("Comment"), asks("Ask for changes")], command: "Comment" },
  share: { help: art("Share"), command: "Share" },
  "copy-link": { help: art("Copy link"), command: "Copy link" },
  "copy-id": { help: art("Copy id for agents"), command: "Copy id for agents" },
  "who-can-read": { help: art("Who can read this"), command: "Who can read this" },
  width: { help: art("Width: normal, medium or full"), command: "Change the width" },
  edit: { help: art("Edit your canvas"), command: "Edit" },
  export: { help: art("Export"), command: "Export" },
  delete: { help: art("Delete"), command: "Delete" },

  request: { help: asks("Reply: go to the request, then the next one"), command: "Go to the request" },
  "question-next": { help: QUESTIONS, command: "Next open question" },
  "question-prev": { help: QUESTIONS, command: "Previous open question" },
  pick: { help: asks("Pick an answer (or ← → in the answers)", ["1–9"]) },
  send: { help: asks("Send the answer", ["enter"]) },
  approve: { help: asks("Approve, allow, or go to the answers") },
  deny: { help: asks("Don't allow, or reject") },
  queue: { help: asks("Add the answer to the queue") },
  "send-note": { help: asks("Send a comment or note") },

  "menu-move": { help: menus("Move in a menu", ["↑", "↓"]) },
  "menu-letter": { help: menus("Run the menu item that shows it", ["a letter"]) },
  "dialog-tab": { help: menus("Next field or button", ["tab"]) },
  // Every action must have its words: a key added to the list without them does not compile.
} satisfies Record<KeyId, KeyWords> & Record<string, KeyWords>;

const ENTRIES: readonly [string, KeyWords][] = Object.entries(WORDS);
const ALL: Readonly<Record<string, readonly string[]>> = KEYS;

function isAction(id: string): id is KeyId {
  return Object.hasOwn(KEYS, id);
}

/** @internal Exported for its tests. */
export function helpOf(w: KeyWords): readonly KeyHelp[] {
  return "group" in w.help ? [w.help] : w.help;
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
    for (const [id, w] of ENTRIES)
      for (const h of helpOf(w)) {
        const combos = ALL[id] ?? [];
        const on = live(combos, singleKeys);
        if (h.group !== group || (combos.length && !on.length)) continue;
        const keys = rows.get(h.label) ?? [];
        keys.push([...(h.keys ?? on.map(showKeys))]);
        rows.set(h.label, keys);
      }
    return { group, rows: [...rows].map(([label, keys]) => ({ label, keys: zip(keys) })) };
  });
  return groups.filter((g) => g.rows.length);
}

/** One line of the command bar. */
interface Command {
  id: KeyId;
  label: string;
  keys: string[];
}

/** The actions the command bar lists, in key-list order, each with the keys that work. */
export function commands(singleKeys = true): Command[] {
  return ENTRIES.flatMap(([id, w]) =>
    isAction(id) && w.command ? [{ id, label: w.command, keys: live(KEYS[id], singleKeys).map(showKeys) }] : [],
  );
}
