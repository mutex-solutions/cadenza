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

/** One of the app's own font files, so the page writes with the faces the rest of the app has. */
export interface PageFont {
  /** The family as the theme names it, such as "Geist Mono". */
  family: string;
  weight: 400 | 500 | 600 | 700;
  /** The TrueType file in base64. */
  data: string;
}

export type PageAction = "undo" | "redo" | "tick" | "checklist" | "table" | "bold" | "italic" | "find" | "focus";

export type ToPage =
  /**
   * Opens a note. The page answers with "text". Pictures of the note before are forgotten: send this note's along.
   * With `caretStays` the page brings the caret's row back in sight when its size changes.
   */
  | {
      type: "open";
      text: string;
      titleLine?: boolean;
      readOnly?: boolean;
      vim?: boolean;
      caretStays?: boolean;
      pictures?: Record<string, string>;
    }
  /** Another version of the open note, made from the text as it was at `count`. Answered by "applied". */
  | { type: "apply"; id: number; text: string; count: number }
  | { type: "look"; look: PageLook }
  /** The app's fonts. The page loads none itself. */
  | { type: "fonts"; fonts: PageFont[] }
  | { type: "readOnly"; on: boolean }
  | { type: "vim"; on: boolean }
  /** Where to draw the open note's attached pictures from, by the file's own name; before the first "open", that note's. */
  | { type: "mentions"; names: Record<string, string>; pattern: string }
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
  | { type: "mention"; handle: string }
  | { type: "selection"; selection: NoteSelection }
  | { type: "applied"; id: number; applied: boolean }
  | { type: "vimMode"; mode: VimMode }
  | { type: "vimCommand"; command: "save" | "leave" }
  /** A key came from a keyboard with real keys, once per page. */
  | { type: "hardwareKeyboard" };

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
  open: {
    text: isText,
    titleLine: maybe(isSwitch),
    readOnly: maybe(isSwitch),
    vim: maybe(isSwitch),
    caretStays: maybe(isSwitch),
    pictures: maybe(isUrls),
  },
  apply: { id: isNumber, text: isText, count: isNumber },
  look: { look: isObject },
  fonts: { fonts: Array.isArray },
  readOnly: { on: isSwitch },
  vim: { on: isSwitch },
  mentions: { names: isUrls, pattern: isText },
  pictures: { urls: isUrls },
  select: { from: isNumber, to: maybe(isNumber) },
  insert: { text: isText },
  picture: { name: isText, description: maybe(isText) },
  do: { action: isText },
  text: {},
};

const FAMILY = /^[A-Za-z0-9 ]{1,40}$/;
const BASE64 = /^[A-Za-z0-9+/]+={0,2}$/;

/**
 * The style rules that give the page the app's fonts. Each file is given under its family's name and under
 * "<family> Variable": the theme names the web's variable fonts, and the phone has the same faces as plain files.
 * Anything that is no font name or no base64 is left out.
 */
export function fontFaceCss(fonts: readonly PageFont[]): string {
  return fonts
    .filter((f) => FAMILY.test(f.family) && [400, 500, 600, 700].includes(f.weight) && BASE64.test(f.data))
    .flatMap((f) =>
      [f.family, `${f.family} Variable`].map(
        (family) => `@font-face{font-family:"${family}";font-weight:${f.weight};src:url(data:font/ttf;base64,${f.data})}`,
      ),
    )
    .join("");
}

/**
 * Whether a key press came from a keyboard with real keys. A keyboard on the screen names no key: Android sends
 * "Unidentified" or "Process" for its letters.
 */
export function fromHardwareKeyboard(event: { key: string; code: string; isComposing?: boolean }): boolean {
  if (event.isComposing || !event.code) return false;
  return (
    /^(Key[A-Z]|Digit[0-9]|Escape|Tab|Arrow(Up|Down|Left|Right)|(Control|Meta|Alt)(Left|Right))$/.test(event.code) &&
    event.key !== "Unidentified" &&
    event.key !== "Process"
  );
}

/** A message for the page, or null for anything else that reaches it. */
export function readToPage(value: unknown): ToPage | null {
  if (typeof value !== "object" || value === null) return null;
  const fields = value as Record<string, unknown>;
  if (typeof fields.type !== "string" || !Object.hasOwn(MESSAGES, fields.type)) return null;
  const checks = Object.entries(MESSAGES[fields.type as ToPage["type"]]);
  return checks.every(([name, check]) => check(fields[name])) ? (value as ToPage) : null;
}

export { joinNote, splitNote } from "../note.ts";
export type { NoteSelection, VimMode } from "../types.ts";

/** The page's text size: the app's Text size times the phone's own, which goes past 3 on an iPhone. */
export function rootSize(scale?: number): string {
  return `${Math.min(Math.max(scale || 1, 0.5), 4) * 100}%`;
}
