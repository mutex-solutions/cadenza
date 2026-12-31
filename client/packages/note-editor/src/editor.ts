// The note editor: CodeMirror 6 with live Markdown, behind the interface in types.ts.
import { noteEditor } from "@cadenza/strings/noteEditor";
import { history, historyKeymap, isolateHistory, redo, redoDepth, undo, undoDepth } from "@codemirror/commands";
import { Compartment, EditorState, type Extension } from "@codemirror/state";
import { EditorView, type ViewUpdate, keymap } from "@codemirror/view";
import { fromVersion, versionChange } from "./apply.ts";
import { checklistItem, pictureBlock, tableBlock } from "./blocks.ts";
import { noteConfig } from "./config.ts";
import { finishedWords } from "./finishedWords.ts";
import { selectionHere } from "./here.ts";
import { noteKeys, redoKey, tickHere } from "./keys.ts";
import { liveMarkdown, redraw } from "./live.ts";
import { look } from "./look.ts";
import { lastPress, wrap } from "./marks.ts";
import { moveKeys } from "./moves.ts";
import type { NoteEditor, NoteEditorOptions, NoteSelection, VimMode } from "./types.ts";
import { wordAndReturn } from "./wordAndReturn.ts";

interface Held {
  next: string;
  from: string;
  done: (applied: boolean) => void;
}

/** Line ends of other systems in text that is put in. What a note already holds keeps its own. */
const ownLines = (text: string): string => text.replace(/\r\n?/g, "\n");

/**
 * Text with a line break that the browser puts in by itself (not a paste, not Return) is put in here instead: read
 * back from the page, it joined two lines above when the top of a long note was out of view.
 */
const linesPutIn = EditorView.domEventHandlers({
  beforeinput(event, view) {
    const text = event.data;
    if (event.inputType !== "insertText" || !text?.includes("\n") || view.composing || view.state.readOnly) return false;
    const { from, to } = view.state.selection.main;
    const put = () => view.state.update(view.state.replaceSelection(text), { userEvent: "input.type", scrollIntoView: true });
    if (!view.state.facet(EditorView.inputHandler).some((handle) => handle(view, from, to, text, put))) view.dispatch(put());
    event.preventDefault();
    return true;
  },
});

/** A phone's keyboard hands over its clipboard as typed text. A word replaced in a Windows line keeps that line's end. */
const linesTyped = EditorView.inputHandler.of((view, from, to, text) => {
  if (view.composing || !text.includes("\r") || view.state.sliceDoc(from, to).includes("\r")) return false;
  const insert = ownLines(text);
  view.dispatch({
    changes: { from, to, insert },
    selection: { anchor: from + insert.length },
    userEvent: "input.type",
    scrollIntoView: true,
  });
  return true;
});

class Editor implements NoteEditor {
  private readonly view: EditorView;
  private readonly said = document.createElement("div");
  private readonly locked = new Compartment();
  private readonly vimKeys = new Compartment();
  private readonly finder = new Compartment();
  private readOnly: boolean;
  private vimNow: Extension = [];
  private findNow: Extension = [];
  private mode: VimMode = "off";
  private vimWanted = false;
  private held: Held | null = null;
  private pointerDown = false;
  private opening = false;
  private readonly released = (): void => {
    this.pointerDown = false;
    this.tryHeld();
  };

  constructor(private readonly options: NoteEditorOptions) {
    this.readOnly = options.readOnly ?? false;
    this.view = new EditorView({ parent: options.parent, state: this.state(options.text) });
    this.said.className = "md-said";
    this.said.setAttribute("role", "status");
    this.said.setAttribute("aria-live", "polite");
    this.view.dom.append(this.said);
    this.view.contentDOM.addEventListener("pointerdown", () => (this.pointerDown = true));
    window.addEventListener("pointerup", this.released);
    window.addEventListener("pointercancel", this.released);
    if (options.vim) void this.setVim(true);
  }

  private lock(): Extension {
    if (!this.readOnly) return [];
    return [
      EditorState.readOnly.of(true),
      EditorView.editable.of(false),
      // No key, command or method changes the text; another version of the note still comes in.
      EditorState.changeFilter.of((tr) => tr.annotation(fromVersion) === true),
      // Still a text box to a screen reader, and it can be focused to read and copy.
      EditorView.contentAttributes.of({ "aria-readonly": "true", tabindex: "0" }),
    ];
  }

  private state(doc: string): EditorState {
    const o = this.options;
    const extensions: Extension[] = [
      this.vimKeys.of(this.vimNow),
      // Only "\n" ends a line, so "\r" stays in the text and Windows files come back unchanged.
      EditorState.lineSeparator.of("\n"),
      EditorView.clipboardInputFilter.of(ownLines),
      history(),
      lastPress,
      this.finder.of(this.findNow),
      redoKey,
      keymap.of([...noteKeys, { key: "Mod-f", run: () => (void this.openFind(), true) }, ...moveKeys, ...historyKeymap]),
      EditorView.lineWrapping,
      EditorView.perLineTextDirection.of(true),
      // The page around it says in CSS how much of its top is covered by bars.
      EditorView.scrollMargins.of((view) => ({ top: parseFloat(getComputedStyle(view.dom).scrollMarginTop) || 0 })),
      linesTyped,
      wordAndReturn(),
      linesPutIn,
      finishedWords(),
      EditorView.contentAttributes.of({
        "aria-label": noteEditor.label,
        spellcheck: "true",
        autocorrect: "on",
        autocapitalize: "sentences",
      }),
      this.locked.of(this.lock()),
      EditorView.domEventHandlers({
        click(event) {
          const name = event.target instanceof Element && event.target.closest<HTMLElement>(".md-mention")?.dataset.handle;
          if (name) o.onMention?.(name);
        },
      }),
      noteConfig.of({
        titleLine: o.titleLine ?? false,
        mentions: o.mentions,
        pictureUrl: (name) => o.pictureUrl?.(name) ?? null,
        announce: (sentence) => (this.said.textContent = sentence),
      }),
      look,
      liveMarkdown,
      EditorView.updateListener.of((update) => this.updated(update)),
    ];
    return EditorState.create({ doc, extensions });
  }

  private updated(update: ViewUpdate): void {
    if (this.opening) return;
    if (update.docChanged) {
      if (this.options.onHistory) {
        const { state, startState } = update;
        const canUndo = undoDepth(state) > 0;
        const canRedo = redoDepth(state) > 0;
        if (canUndo !== Boolean(undoDepth(startState)) || canRedo !== Boolean(redoDepth(startState))) {
          this.options.onHistory(canUndo, canRedo);
        }
      }
      const version = update.transactions.every((tr) => !tr.docChanged || tr.annotation(fromVersion) === true);
      this.options.onChange?.({ fromVersion: version, composing: update.view.composing });
    }
    if (update.docChanged || update.selectionSet) this.options.onSelection?.(selectionHere(update.state));
    if (update.transactions.some((tr) => tr.effects.some((e) => e.is(redraw) && e.value === "composed"))) this.tryHeld();
  }

  /** Applies the waiting version once no word is being composed and nothing is being dragged. */
  private tryHeld(): void {
    const held = this.held;
    if (!held || this.view.composing || this.view.compositionStarted || this.pointerDown) return;
    this.held = null;
    if (this.view.state.sliceDoc() !== held.from) return held.done(false);
    const change = versionChange(this.view.state, held.next);
    // Lines that come in above the part in view would push it down the screen: hold the page where it is.
    this.view.dispatch({ ...change, effects: this.view.scrollSnapshot().map(change.changes) ?? [] });
    held.done(true);
  }

  text(): string {
    return this.view.state.sliceDoc();
  }

  lines(): Iterable<string> {
    return this.view.state.doc.iterLines();
  }

  setText(text: string): void {
    this.held?.done(false);
    this.held = null;
    // Chrome on Android types into a copy of the text (EditContext) that setState leaves on the old note, and what
    // is typed next is lost: bring the copy along with a change first.
    this.opening = true;
    const all = { from: 0, to: this.view.state.doc.length, insert: this.view.state.toText(text) };
    this.view.dispatch({ changes: all, selection: { anchor: 0 }, annotations: fromVersion.of(true) });
    this.opening = false;
    this.view.setState(this.state(text));
    this.options.onHistory?.(false, false);
  }

  applyVersion(next: string, from: string): Promise<boolean> {
    return new Promise((done) => {
      this.held?.done(false);
      this.held = { next, from, done };
      this.tryHeld();
    });
  }

  selection(): NoteSelection {
    return selectionHere(this.view.state);
  }

  select(from: number, to = from): void {
    this.view.dispatch({ selection: { anchor: from, head: to }, scrollIntoView: true });
  }

  insert(text: string): void {
    // A quick Backspace after a paste must not join the deletion to the insertion.
    this.view.dispatch(this.view.state.replaceSelection(ownLines(text)), {
      userEvent: "input",
      annotations: isolateHistory.of("full"),
      scrollIntoView: true,
    });
  }

  insertPicture(name: string, description = noteEditor.picture): void {
    this.view.dispatch(pictureBlock(this.view.state, name, description));
  }

  insertChecklist(): void {
    this.view.dispatch(checklistItem(this.view.state));
  }

  insertTable(): void {
    this.view.dispatch(tableBlock(this.view.state));
  }

  toggleTick(): boolean {
    return tickHere(this.view);
  }

  bold(): void {
    this.view.dispatch(wrap(this.view.state, "**"));
  }

  italic(): void {
    this.view.dispatch(wrap(this.view.state, "*"));
  }

  undo(): void {
    undo(this.view);
  }

  redo(): void {
    redo(this.view);
  }

  async openFind(): Promise<void> {
    const { find, openFind } = await import("./find.ts");
    if (this.findNow !== find) {
      this.findNow = find;
      this.view.dispatch({ effects: this.finder.reconfigure(find) });
    }
    openFind(this.view);
  }

  setReadOnly(on: boolean): void {
    this.readOnly = on;
    this.view.dispatch({ effects: this.locked.reconfigure(this.lock()) });
  }

  async setVim(on: boolean): Promise<void> {
    this.vimWanted = on;
    if (on === (this.mode !== "off")) return;
    if (on) {
      const { vimKeys } = await import("./vim.ts");
      // Switched off again, or already on through another call, while the code was loading.
      if (!this.vimWanted || this.mode !== "off") return;
      this.vimNow = vimKeys({ onMode: (mode) => this.setMode(mode), onCommand: (command) => this.options.onVimCommand?.(command) });
    } else {
      this.vimNow = [];
    }
    this.view.dispatch({ effects: this.vimKeys.reconfigure(this.vimNow) });
    if (!on) this.setMode("off");
  }

  private setMode(mode: VimMode): void {
    if (mode === this.mode) return;
    this.mode = mode;
    this.options.onVimMode?.(mode);
  }

  vimMode(): VimMode {
    return this.mode;
  }

  refreshMentions(): void {
    if (!this.view.composing) this.view.dispatch({ effects: redraw.of("mentions") });
  }

  refreshPictures(): void {
    this.view.dispatch({ effects: redraw.of("pictures") });
  }

  focus(): void {
    this.view.focus();
  }

  composing(): boolean {
    return this.view.composing;
  }

  destroy(): void {
    this.held?.done(false);
    this.held = null;
    window.removeEventListener("pointerup", this.released);
    window.removeEventListener("pointercancel", this.released);
    this.view.destroy();
  }
}

/** Starts an editor inside `options.parent`. */
export function createNoteEditor(options: NoteEditorOptions): NoteEditor {
  return new Editor(options);
}
