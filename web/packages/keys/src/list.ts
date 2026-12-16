/**
 * The one list of keys (ADR-0009): it runs the actions, renders the `?` list
 * and decides what the single-key switch turns off. Browser-safe keys only.
 * Wording follows the mock's key list.
 */

export type KeyGroup = "Anywhere" | "Library" | "Reading" | "When an agent asks";

const KEY_GROUPS: readonly KeyGroup[] = ["Anywhere", "Library", "Reading", "When an agent asks"];

/** How one row of the `?` list reads. */
export interface KeyHelp {
  group: KeyGroup;
  /** The keys as shown, e.g. ["↑", "↓"]. */
  keys: string[];
  label: string;
}

export interface KeyEntry {
  id: string;
  /** Combos that run it, e.g. ["/", "ctrl K"]. Empty for a row that only explains (tab). */
  combos: string[];
  /** Its row in the `?` list; actions sharing a row (↑ and ↓) list it once. */
  help?: KeyHelp;
}

const any = (keys: string[], label: string): KeyHelp => ({ group: "Anywhere", keys, label });
const lib = (keys: string[], label: string): KeyHelp => ({ group: "Library", keys, label });
const read = (keys: string[], label: string): KeyHelp => ({ group: "Reading", keys, label });
const asks = (keys: string[], label: string): KeyHelp => ({ group: "When an agent asks", keys, label });

export const KEY_LIST = [
  { id: "search", combos: ["/", "ctrl K"], help: any(["/", "ctrl K"], "Find an artifact") },
  { id: "help", combos: ["?"], help: any(["?"], "This list") },
  { id: "back", combos: ["esc"], help: any(["esc"], "Close, clear, or go back one step") },
  { id: "undo", combos: ["ctrl Z"], help: any(["ctrl Z"], "Undo the last action") },
  { id: "settings", combos: [","], help: any([","], "Settings") },
  { id: "areas", combos: [], help: any(["tab"], "Next area: search, filters, list, artifact") },
  { id: "list-next", combos: ["↓", "j"], help: lib(["↑", "↓"], "Move in the list (also j k)") },
  { id: "list-prev", combos: ["↑", "k"] },
  { id: "list-first", combos: ["home"], help: lib(["home", "end"], "First or last") },
  { id: "list-last", combos: ["end"] },
  { id: "list-page-down", combos: ["pgdn"], help: lib(["pgup", "pgdn"], "Ten at a time") },
  { id: "list-page-up", combos: ["pgup"] },
  { id: "open", combos: ["enter"], help: lib(["enter"], "Open it") },
  { id: "filters", combos: ["f"], help: lib(["f"], "Filters, then ← →") },
  { id: "sidebar-toggle", combos: ["shift L"], help: lib(["shift L"], "Show or hide the sidebar") },
  { id: "scroll", combos: [], help: read(["space", "pgdn"], "Scroll down (shift space, pgup: up)") },
  { id: "artifact-next", combos: ["j"], help: read(["j", "k"], "Next or previous artifact") },
  { id: "artifact-prev", combos: ["k"] },
  { id: "sidebar-focus", combos: ["l"], help: read(["l"], "Go to the sidebar") },
  { id: "round-prev", combos: ["["], help: read(["[", "]"], "Previous or next round") },
  { id: "round-next", combos: ["]"] },
  { id: "menu", combos: ["."], help: read(["."], "Menu, then a letter (on a row: that row's menu)") },
  { id: "comment", combos: ["c"], help: read(["c"], "Comment on the block in view") },
  { id: "star", combos: ["*"], help: read(["*"], "Star or unstar") },
  // The artifact screen's own actions, also reachable by letter while reading.
  { id: "edit", combos: ["e"] },
  { id: "share", combos: ["s"] },
  { id: "who-can-read", combos: ["w"] },
  { id: "export", combos: ["x"] },
  { id: "copy-id", combos: ["i"] },
  { id: "unpublish", combos: ["u"] },
  { id: "delete", combos: ["d"] },
  { id: "request", combos: ["r"], help: asks(["r"], "Jump to the request") },
  { id: "pick", combos: ["1", "2", "3", "4", "5", "6", "7", "8", "9"], help: asks(["1–9"], "Pick an answer (or ← → in the answers)") },
  { id: "send", combos: [], help: asks(["enter"], "Send the answer") },
  { id: "approve", combos: ["a"], help: asks(["a"], "Approve") },
  { id: "allow", combos: ["y"], help: asks(["y", "n"], "Allow or don't") },
  { id: "deny", combos: ["n"] },
  { id: "send-note", combos: ["ctrl enter"], help: asks(["ctrl enter"], "Send a comment or note") },
] as const satisfies readonly KeyEntry[];

export type KeyId = (typeof KEY_LIST)[number]["id"];

/** The `?` list: each group with its rows, in order. */
export function helpRows(): { group: KeyGroup; rows: KeyHelp[] }[] {
  return KEY_GROUPS.map((group) => ({
    group,
    rows: (KEY_LIST as readonly KeyEntry[]).flatMap((k) => (k.help && k.help.group === group ? [k.help] : [])),
  }));
}
