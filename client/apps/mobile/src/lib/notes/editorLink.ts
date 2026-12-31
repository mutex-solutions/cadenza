// The app's end of the talk with the note editor's page (the WebView). It keeps a copy of the page's text from the
// page's small change messages, so the app never has to ask for the whole text while somebody types.
import { mentionPattern } from "@cadenza/app-state";
import {
  TextCopy,
  type PageAction,
  type PageFont,
  type PageLook,
  type ToHost,
  type ToPage,
  type NoteSelection,
} from "@cadenza/note-editor/phone";

/** Largest message the app takes from the page, in characters: a whole note of 100,000 characters fits, escaped. */
const MAX_MESSAGE = 700_000;

type Fields = Record<string, unknown>;
const isObject = (v: unknown): v is Fields => typeof v === "object" && v !== null && !Array.isArray(v);
const isCount = (v: unknown) => Number.isInteger(v) && (v as number) >= 0;

/** What each message must carry: one that carries something else is dropped. */
const HOST_KINDS: Record<ToHost["type"], (m: Fields) => boolean> = {
  ready: () => true,
  text: (m) => isCount(m.count) && typeof m.text === "string",
  change: (m) =>
    isCount(m.count) &&
    isCount(m.length) &&
    Array.isArray(m.changes) &&
    m.changes.every((c: unknown) => isObject(c) && isCount(c.from) && isCount(c.to) && typeof c.insert === "string"),
  mention: (m) => typeof m.handle === "string" && /^[a-z0-9][a-z0-9_.-]{1,31}$/.test(m.handle),
  selection: (m) => isObject(m.selection),
  applied: (m) => isCount(m.id),
  vimMode: () => true,
  vimCommand: () => true,
  hardwareKeyboard: () => true,
};

/** A message from the page, or null for anything else. */
function readToHost(raw: string): ToHost | null {
  if (raw.length > MAX_MESSAGE) return null;
  try {
    const v: unknown = JSON.parse(raw);
    if (!isObject(v) || typeof v.type !== "string" || !Object.hasOwn(HOST_KINDS, v.type)) return null;
    return HOST_KINDS[v.type as ToHost["type"]](v) ? (v as unknown as ToHost) : null;
  } catch {
    return null;
  }
}

export interface EditorOpen {
  text: string;
  /** The first line is the note's title; it is, unless this says no. */
  titleLine?: boolean;
  readOnly?: boolean;
  vim?: boolean;
  /** The page brings the caret's row back in sight when its size changes. */
  caretStays?: boolean;
}

export interface EditorEvents {
  /** The text in the page changed. `typed` is false for a change the app asked for (another version). */
  onText?: (text: string, how: { typed: boolean; composing: boolean }) => void;
  onMention?: (handle: string) => void;
  onSelection?: (selection: NoteSelection) => void;
  onVimCommand?: (command: "save" | "leave") => void;
  onHardwareKeyboard?: () => void;
  /** The page shows the note the app opened. */
  onShown?: () => void;
}

export class EditorLink {
  private copy = new TextCopy();
  private ready = false;
  private wanted: EditorOpen | undefined;
  /** What the page needs to hear again whenever it starts anew. */
  private setup: ToPage[] = [];
  private applies = new Map<number, (applied: boolean) => void>();
  private nextApply = 1;
  private shown = false;
  /** The page that is loaded now was given a note. */
  private opened = false;
  private urls: Record<string, string> = {};

  constructor(
    private readonly post: (message: ToPage) => void,
    private readonly events: EditorEvents,
  ) {}

  /** The text as the page has it; undefined until the page shows the note. */
  get text(): string | undefined {
    return this.shown ? this.copy.text : undefined;
  }

  open(open: EditorOpen): void {
    this.wanted = open;
    this.shown = false;
    if (this.ready) this.sendOpen();
  }

  look(look: PageLook): void {
    this.keep({ type: "look", look });
  }

  fonts(fonts: PageFont[]): void {
    this.keep({ type: "fonts", fonts });
  }

  mentions(names?: Record<string, string>): void {
    if (!names && !this.setup.some((s) => s.type === "mentions")) return;
    this.keep({ type: "mentions", names: names ?? {}, pattern: mentionPattern });
  }

  pictures(urls: Record<string, string>): void {
    this.urls = urls;
    this.keep({ type: "pictures", urls });
  }

  readOnly(on: boolean): void {
    if (this.wanted) this.wanted = { ...this.wanted, readOnly: on };
    if (this.shown) this.post({ type: "readOnly", on });
  }

  vim(on: boolean): void {
    if (this.wanted) this.wanted = { ...this.wanted, vim: on };
    if (this.shown) this.post({ type: "vim", on });
  }

  act(action: PageAction): void {
    if (this.shown) this.post({ type: "do", action });
  }

  picture(name: string, description?: string): void {
    if (this.shown) this.post({ type: "picture", name, description });
  }

  /**
   * Brings another version into the page, made from the text `from`. False, with nothing changed, when the page's
   * text is no longer `from`: the person typed on. Merge again and call again.
   */
  apply(next: string, from: string): Promise<boolean> {
    if (!this.shown) {
      // The page shows nothing yet: it opens with the other version.
      if (this.wanted?.text !== from) return Promise.resolve(false);
      this.wanted = { ...this.wanted, text: next };
      if (this.ready) this.sendOpen();
      return Promise.resolve(true);
    }
    if (this.copy.text !== from) return Promise.resolve(false);
    if (next === from) return Promise.resolve(true);
    const id = this.nextApply++;
    return new Promise((resolve) => {
      this.applies.set(id, resolve);
      this.post({ type: "apply", id, text: next, count: this.copy.count });
    });
  }

  /** A message from the page, as the WebView hands it over. */
  receive(raw: string): void {
    const m = readToHost(raw);
    if (!m) return;
    switch (m.type) {
      case "ready":
        // Also after the system threw the page away and loaded it again: it is empty then.
        this.ready = true;
        this.opened = false;
        // What was typed into the page that is gone goes into the new one.
        if (this.shown && this.wanted) this.wanted = { ...this.wanted, text: this.copy.text };
        this.shown = false;
        this.failApplies();
        for (const s of this.setup) this.post(s);
        if (this.wanted) this.sendOpen();
        return;
      case "text":
      case "change":
        return this.took(m);
      case "mention":
        return this.events.onMention?.(m.handle);
      case "selection":
        return this.events.onSelection?.(m.selection);
      case "applied": {
        const done = this.applies.get(m.id);
        this.applies.delete(m.id);
        return done?.(m.applied === true);
      }
      case "vimCommand":
        if (m.command === "save" || m.command === "leave") this.events.onVimCommand?.(m.command);
        return;
      case "hardwareKeyboard":
        return this.events.onHardwareKeyboard?.();
      case "vimMode":
        return;
    }
  }

  /** The WebView is gone: nothing waits for the page any more. */
  close(): void {
    this.ready = false;
    this.shown = false;
    this.failApplies();
  }

  private took(m: Extract<ToHost, { type: "text" | "change" }>): void {
    if (!this.copy.take(m)) {
      this.post({ type: "text" });
      return;
    }
    if (m.type === "text") {
      if (this.shown) return this.events.onText?.(this.copy.text, { typed: true, composing: false });
      this.shown = true;
      return this.events.onShown?.();
    }
    if (this.shown) this.events.onText?.(this.copy.text, { typed: !m.fromVersion, composing: m.composing === true });
  }

  private sendOpen(): void {
    const w = this.wanted;
    if (!w) return;
    this.copy = new TextCopy();
    // A page that opens another text forgets the pictures it was told of.
    const pictures = this.opened ? { pictures: this.urls } : {};
    this.opened = true;
    const { text, titleLine = true, readOnly, vim, caretStays } = w;
    this.post({ type: "open", text, titleLine, readOnly, vim, caretStays, ...pictures });
  }

  private keep(message: ToPage): void {
    this.setup = [...this.setup.filter((s) => s.type !== message.type), message];
    if (this.ready) this.post(message);
  }

  private failApplies(): void {
    for (const done of this.applies.values()) done(false);
    this.applies.clear();
  }
}

/** The script that hands one message to the page. */
export function toPageScript(message: ToPage): string {
  // Line separators end a line of script in older WebViews.
  const json = JSON.stringify(message)
    .replace(/\u2028/g, "\\u2028")
    .replace(/\u2029/g, "\\u2029")
    .replace(/</g, "\\u003c");
  return `window.CadenzaNoteEditor&&window.CadenzaNoteEditor.receive(${json});true;`;
}
