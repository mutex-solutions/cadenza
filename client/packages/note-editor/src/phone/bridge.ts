// What the phone app and the editor's page inside its WebView say to each other. The app calls
// `CadenzaNoteEditor.receive(message)` in the page; the page posts its messages to the app as JSON.
// The page sends changes, not the whole text, on every key; `applyChanges` keeps the app's copy equal.
import type { NoteSelection, VimMode } from "../types.ts";
import type { TextChange } from "../version.ts";

/** The app's look, by the names of @cadenza/tokens. */
export interface PageLook {
  mode: "light" | "dark";
  style?: string;
  scheme?: string;
  font?: string;
  /** The Text size scale: 1 is the default. */
  scale?: number;
}

export type PageAction = "undo" | "redo" | "tick" | "checklist" | "table" | "bold" | "italic" | "find" | "focus";

export type ToPage =
  /** Opens a note. The page answers with "text". Pictures of the note before are forgotten: send this note's along. */
  | { type: "open"; text: string; titleLine?: boolean; readOnly?: boolean; vim?: boolean; pictures?: Record<string, string> }
  /** Another version of the open note, made from the text as it was at `count`. Answered by "applied". */
  | { type: "apply"; id: number; text: string; count: number }
  | { type: "look"; look: PageLook }
  | { type: "readOnly"; on: boolean }
  | { type: "vim"; on: boolean }
  /** Where to draw the open note's attached pictures from, by the file's own name; before the first "open", that note's. */
  | { type: "pictures"; urls: Record<string, string> }
  | { type: "select"; from: number; to?: number }
  | { type: "insert"; text: string }
  | { type: "picture"; name: string; description?: string }
  | { type: "do"; action: PageAction }
  /** Asks for the whole text, after the app lost a change. */
  | { type: "text" };

export type ToHost =
  | { type: "ready" }
  /** The whole text, and the page's count of changes. The count goes on when another note is opened. */
  | { type: "text"; count: number; text: string }
  /** The text changed: `count` goes up by one each time, and `length` is that of the text afterwards. */
  | { type: "change"; count: number; changes: TextChange[]; length: number; fromVersion: boolean; composing: boolean }
  | { type: "selection"; selection: NoteSelection }
  | { type: "applied"; id: number; applied: boolean }
  | { type: "vimMode"; mode: VimMode }
  | { type: "vimCommand"; command: "save" | "leave" };

/** The text after the changes of one "change" message. */
export function applyChanges(text: string, changes: readonly TextChange[]): string {
  let out = "";
  let at = 0;
  for (const change of changes) {
    out += text.slice(at, change.from) + change.insert;
    at = change.to;
  }
  return out + text.slice(at);
}

/** The app's copy of the text. `take` is false when a message was lost: ask the page for "text" then. */
export class TextCopy {
  text = "";
  count = -1;

  take(message: Extract<ToHost, { type: "text" | "change" }>): boolean {
    if (message.type === "text") {
      this.text = message.text;
      this.count = message.count;
      return true;
    }
    if (message.count !== this.count + 1) return false;
    const next = applyChanges(this.text, message.changes);
    if (next.length !== message.length) return false;
    this.text = next;
    this.count = message.count;
    return true;
  }
}

type Check = (value: unknown) => boolean;
const isText: Check = (v) => typeof v === "string";
const isNumber: Check = (v) => typeof v === "number" && Number.isInteger(v) && v >= 0;
const isSwitch: Check = (v) => typeof v === "boolean";
const isObject: Check = (v) => typeof v === "object" && v !== null && !Array.isArray(v);
const isUrls: Check = (v) => isObject(v) && Object.values(v as object).every(isText);
const maybe =
  (check: Check): Check =>
  (v) =>
    v === undefined || check(v);

/** What each message must carry. One that carries less would clear or break the open note. */
const MESSAGES: Record<ToPage["type"], Record<string, Check>> = {
  open: { text: isText, titleLine: maybe(isSwitch), readOnly: maybe(isSwitch), vim: maybe(isSwitch), pictures: maybe(isUrls) },
  apply: { id: isNumber, text: isText, count: isNumber },
  look: { look: isObject },
  readOnly: { on: isSwitch },
  vim: { on: isSwitch },
  pictures: { urls: isUrls },
  select: { from: isNumber, to: maybe(isNumber) },
  insert: { text: isText },
  picture: { name: isText, description: maybe(isText) },
  do: { action: isText },
  text: {},
};

/** A message for the page, or null for anything else that reaches it. */
export function readToPage(value: unknown): ToPage | null {
  if (typeof value !== "object" || value === null) return null;
  const fields = value as Record<string, unknown>;
  if (typeof fields.type !== "string" || !Object.hasOwn(MESSAGES, fields.type)) return null;
  const checks = Object.entries(MESSAGES[fields.type as ToPage["type"]]);
  return checks.every(([name, check]) => check(fields[name])) ? (value as ToPage) : null;
}
