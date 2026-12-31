// What somebody types between Edit or New note and the moment the editor stands. A field nobody sees takes it, so the
// keyboard, an input method and a screen reader are in a text from the first moment. Its text, and the keys that do
// something to the text around it, go into the editor in the order they came.
import { askLeaving } from "@cadenza/app-state";
import type { NoteEditor } from "@cadenza/note-editor";
import { S } from "@cadenza/strings";
import { earlyNote } from "@cadenza/strings/noteEditor";
import { composing } from "@cadenza/ui-web";
import { movesMade, subscribe } from "../../../app/router.tsx";
import { clipOf, wordsOf, type Clip, type Paste } from "./pastedText.ts";

type Step = { text: string; pasted?: boolean; clip?: Clip } | { key: KeyboardEventInit & { key: string } } | { files: File[] };

/** The addresses a note is written at, also on another source. */
const WRITING = /^(\/sources\/[^/]+)?\/(a\/[^/]+\/edit|new(\/[^/]+)?)$/;
const KEYS = /^(Enter|Backspace|Delete|Escape|Home|End|Page(Up|Down)|Arrow\w+)$/;
/** With Ctrl or Cmd: select all, bold, find, italic, redo and undo. */
const COMMANDS = /^[abfiyz]$/i;
const MAC = /Mac|iP/.test(navigator.platform);
/** So long the way out waits for the note's page, and then for the editor. */
export const SETTLE_MS = 2_000;

/** A key the editor acts on. Alt with an arrow is the browser's Back, but not on a Mac. */
function isEditorKey(e: KeyboardEvent): boolean {
  if (e.altKey && !MAC) return false;
  return KEYS.test(e.key) || ((e.ctrlKey || e.metaKey) && COMMANDS.test(e.key));
}

/** The key that opened the note is still down: until it is let go it writes nothing, here or in the editor. */
function untilLetGo(): void {
  const over = new AbortController();
  const held = (e: KeyboardEvent) => {
    if (!e.repeat) return over.abort();
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  for (const type of ["keydown", "keyup"] as const) window.addEventListener(type, held, { capture: true, signal: over.signal });
}

export class TypedAhead {
  private readonly field = document.createElement("textarea");
  private steps: Step[] = [];
  private composes = false;
  private readonly over = new AbortController();
  private readonly waiting = new Set<() => void>();
  /** The note's page is there: it asks before it is left. */
  private taken = false;

  constructor() {
    const { field } = this;
    const { signal } = this.over;
    field.className = "sr-only";
    // Smaller letters make an iPhone zoom in, and without pre-wrap Safari writes a no-break space for each space.
    field.style.cssText = "position:fixed;top:0;font-size:16px;white-space:pre-wrap";
    field.setAttribute("aria-label", earlyNote);
    field.setAttribute("autocapitalize", "sentences");
    field.addEventListener("keydown", (e) => this.key(e), { signal });
    field.addEventListener("paste", (e) => this.paste(e), { signal });
    field.addEventListener("compositionstart", () => (this.composes = true), { signal });
    field.addEventListener("compositionend", () => (this.composes = false), { signal });
    window.addEventListener("beforeunload", (e) => this.any() && e.preventDefault(), { signal });
    signal.addEventListener(
      "abort",
      askLeaving(() => (this.taken || !this.any() ? undefined : this.mayLeave())),
    );
    untilLetGo();
    document.body.append(field);
    field.focus({ preventScroll: true });
  }

  private key(e: KeyboardEvent): void {
    if (composing(e) || !isEditorKey(e)) return;
    e.preventDefault();
    this.flush();
    const { key, code, ctrlKey, metaKey, shiftKey, altKey } = e;
    this.steps.push({ key: { key, code, ctrlKey, metaKey, shiftKey, altKey } });
  }

  private paste(e: ClipboardEvent): void {
    const data = e.clipboardData;
    if (!data) return;
    e.preventDefault();
    this.flush();
    const clip = clipOf(data);
    const text = clip && clip.plain === undefined ? wordsOf(clip.html) : data.getData("text/plain") || data.getData("text/uri-list");
    if (text) this.steps.push({ text, pasted: true, clip });
    if (data.files.length) this.steps.push({ files: [...data.files] });
  }

  private flush(): void {
    if (this.field.value) this.steps.push({ text: this.field.value });
    this.field.value = "";
  }

  /** Lets go whoever waits for the page or the editor. */
  settled(): void {
    for (const go of this.waiting) go();
    this.waiting.clear();
  }

  /** Resolves with the next of these, when the editor couldn't be had, or after two seconds. */
  settles(): Promise<void> {
    return new Promise((r) => {
      this.waiting.add(r);
      setTimeout(r, SETTLE_MS);
    });
  }

  /** The page's own file isn't here yet. Once it is, the page asks; when it doesn't come, the browser does. */
  private async mayLeave(): Promise<boolean> {
    await this.settles();
    return this.taken || !this.any() || confirm(`${S.leaving.title}. ${S.leaving.leave}?`);
  }

  get open(): boolean {
    return !this.over.signal.aborted;
  }

  /** Something was typed that the editor doesn't have. */
  any(): boolean {
    return !!this.field.value || this.steps.some((s) => !("key" in s) || /^(Enter|Backspace|Delete)$/.test(s.key.key));
  }

  /** The words, to copy. */
  text(): string {
    const parts = this.steps.map((s) => ("text" in s ? s.text : "key" in s && s.key.key === "Enter" ? "\n" : ""));
    return parts.join("") + this.field.value;
  }

  take(): this {
    this.taken = true;
    this.settled();
    return this;
  }

  /**
   * Puts all of it in at the editor's caret, and the keyboard goes on there. A word being composed is finished first.
   * Into a locked note nothing goes: words wait here until it opens, or for the way out.
   */
  async into(
    editor: NoteEditor,
    vim: boolean,
    addFiles: (files: File[]) => void,
    locked = () => false,
    paste: Paste = () => false,
  ): Promise<void> {
    if (vim) await editor.setVim(true).catch(() => undefined);
    while (this.composes && this.open)
      await new Promise((r) => this.field.addEventListener("compositionend", () => setTimeout(r), { once: true }));
    if (!this.open || (locked() && this.any())) return;
    this.flush();
    editor.focus();
    const press = (key: KeyboardEventInit) =>
      !document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { ...key, cancelable: true }));
    for (const step of this.steps) {
      if ("key" in step) press(step.key);
      else if ("files" in step) addFiles(step.files);
      else if (step.clip && paste(editor, step.clip)) continue;
      else if (step.pasted || editor.vimMode() === "off") editor.insert(step.text);
      // With Vim keys a letter is a command first.
      else for (const key of step.text) if (!press({ key }) && editor.vimMode() !== "normal") editor.insert(key);
    }
    this.end();
  }

  /** Gives the page its keys back, unless there are words to keep. */
  rest(): void {
    if (!this.any()) this.end();
  }

  end(): void {
    if (now === this) now = undefined;
    this.steps = [];
    this.field.value = "";
    this.over.abort();
    this.field.remove();
    this.settled();
  }
}

let now: TypedAhead | undefined;

/** What was typed since the note was opened, for its page. It takes what is typed from here on, too. */
export const typedAhead = (): TypedAhead => (now ??= new TypedAhead()).take();

/** The screen that opened isn't the note's page. */
export const noTyping = (): void => now?.end();

/** Nothing more can be done with what is typed until somebody tries again. */
export const restTyping = (): void => now?.rest();

let move = movesMade();
function moved(): void {
  if (move === movesMade()) return;
  move = movesMade();
  now?.end();
  if (WRITING.test(location.pathname)) now = new TypedAhead();
}
// However a note is opened: a button, a key, a row, the browser's Back. Tests of the build load this without a page.
if (globalThis.window) subscribe(moved);
