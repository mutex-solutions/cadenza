// A stand-in for the note editor in page tests: a plain text box with the editor's interface. The real editor has
// its own browser tests; here the page around it is tested.
import type { NoteEditor, NoteEditorOptions, NoteSelection, VimMode } from "@cadenza/note-editor";

export interface FakeEditor extends NoteEditor {
  box: HTMLTextAreaElement;
  options: NoteEditorOptions;
  /** The person types: the whole text is replaced. */
  type(text: string): void;
  /** While true, a version waits, as it does while a keyboard composes a word. */
  busy: boolean;
  destroyed: boolean;
}

export const made: FakeEditor[] = [];

const nothing = () => undefined;
/** What the page only passes on. */
const NOT_HERE = { bold: nothing, italic: nothing, undo: nothing, redo: nothing };

/** While busy is true a version waits; it goes on, or gives up, when that ends. */
function busyWith(box: HTMLElement, ended: () => void): PropertyDescriptor {
  return {
    get: () => !!box.dataset.busy,
    set: (on: boolean) => {
      if (on) box.dataset.busy = "1";
      else {
        delete box.dataset.busy;
        ended();
      }
    },
  };
}

function taskOn(line: string): NoteSelection["task"] {
  return line.startsWith("- [ ] ") ? "open" : line.startsWith("- [x] ") ? "done" : null;
}

/** The text with the box on its last line ticked, or not. */
function ticked(text: string, on: boolean): string {
  const at = text.lastIndexOf("\n") + 1;
  return text.slice(0, at) + text.slice(at).replace(on ? "- [ ] " : "- [x] ", on ? "- [x] " : "- [ ] ");
}

function textBox(options: NoteEditorOptions): HTMLTextAreaElement {
  const box = document.createElement("textarea");
  box.setAttribute("aria-label", "Canvas text");
  box.value = options.text;
  box.readOnly = !!options.readOnly;
  options.parent.append(box);
  // As the editor: the caret starts at the very beginning.
  box.setSelectionRange(0, 0);
  return box;
}

export function createNoteEditor(options: NoteEditorOptions): NoteEditor {
  const box = textBox(options);
  let vim: VimMode = options.vim ? "normal" : "off";
  let waiting: (() => void) | undefined;
  const changed = (fromVersion = false) => options.onChange?.({ fromVersion, composing: false });
  const add = (text: string) => {
    box.value += text;
    changed();
  };
  const task = () => taskOn(box.value.split("\n").at(-1) ?? "");
  const editor: FakeEditor = {
    ...NOT_HERE,
    box,
    options,
    busy: false,
    destroyed: false,
    type(text) {
      box.value = text;
      changed();
      options.onSelection?.({ from: text.length, to: text.length, task: task() });
    },
    text: () => box.value,
    firstLine: () => splitNote(box.value).title,
    setText: (text) => void (box.value = text),
    applyVersion: (next, from) =>
      new Promise((done) => {
        const go = () => {
          waiting = undefined;
          if (box.value !== from) return done(false);
          box.value = next;
          changed(true);
          done(true);
        };
        if (editor.busy) waiting = go;
        else go();
      }),
    selection: () => ({ from: box.value.length, to: box.value.length, task: task() }),
    select: (from, to = from) => box.setSelectionRange(from, to),
    insert: add,
    insertPicture: (name, description = "Picture") => add(`\n![${description}](${name})\n`),
    insertChecklist: () => {
      add("\n- [ ] ");
      options.onSelection?.({ from: 0, to: 0, task: "open" });
    },
    insertTable: () => add("\n| A | B |\n| --- | --- |\n|  |  |\n"),
    toggleTick: () => {
      const now = task();
      if (!now) return false;
      box.value = ticked(box.value, now === "open");
      changed();
      options.onSelection?.({ from: 0, to: 0, task: task() });
      return true;
    },
    openFind: () => Promise.resolve(void box.setAttribute("data-find", "open")),
    setReadOnly: (on) => void (box.readOnly = on),
    setVim: (on) => {
      vim = on ? "normal" : "off";
      options.onVimMode?.(vim);
      return Promise.resolve();
    },
    vimMode: () => vim,
    refreshPictures: () => void box.setAttribute("data-pictures", String(Number(box.getAttribute("data-pictures") ?? 0) + 1)),
    // As in a browser: nothing hidden takes the focus.
    focus: () => void (box.closest("[hidden]") ?? box.focus()),
    composing: () => editor.busy,
    destroy: () => {
      editor.destroyed = true;
      waiting?.();
      box.remove();
    },
  };
  const busy = busyWith(box, () => waiting?.());
  Object.defineProperty(editor, "busy", busy);
  made.push(editor);
  return editor;
}

export function joinNote(title: string, body: string): string {
  return `${title}\n${body}`;
}

export function splitNote(text: string): { title: string; body: string } {
  const at = text.indexOf("\n");
  return at < 0 ? { title: text, body: "" } : { title: text.slice(0, at), body: text.slice(at + 1) };
}
