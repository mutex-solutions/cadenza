// The editor as the pages around it see it.

/** "off" while Vim keys are switched off. */
export type VimMode = "off" | "insert" | "normal" | "visual" | "replace";

export interface NoteSelection {
  /** Both ends as offsets into `text()`; equal for a caret. */
  from: number;
  to: number;
  /** The checklist item on the caret's line, for a Tick button: its state, or null when the line is no item. */
  task: "done" | "open" | null;
  /** What is written or selected here is bold, or italic: the button for it reads as on. */
  bold?: boolean;
  italic?: boolean;
}

export interface NoteChange {
  /** True when the text changed through `applyVersion`, not through the person writing. */
  fromVersion: boolean;
  /** True while a keyboard is in the middle of a word (Telex, IME): the text holds the half-made word. */
  composing: boolean;
}

/** An attachment drawn by the host instead of an image returns its cleanup when mounted. */
export type PictureSource = string | ((box: HTMLElement) => () => void);

export interface NoteEditorOptions {
  /** The element the editor fills. */
  parent: HTMLElement;
  text: string;
  /** Draws the first line as the note's title; `joinNote` and `splitNote` turn a title and a body into one text and back. */
  titleLine?: boolean;
  readOnly?: boolean;
  vim?: boolean;
  /**
   * Where to draw a picture from, by the file's own name ("my photo.png", also where the text says
   * "my%20photo.png"); null for a name that is not attached. The editor asks
   * nobody else, so a picture from the open web is never loaded.
   */
  pictureUrl?: (name: string) => PictureSource | null;
  /** Only names on this original, never a directory. */
  mentions?: () => { names: Record<string, string>; pattern: RegExp } | undefined;
  onMention?: (handle: string) => void;
  /** When a command becomes available or runs out of steps. Both start off. */
  onHistory?: (canUndo: boolean, canRedo: boolean) => void;
  onChange?: (change: NoteChange) => void;
  onSelection?: (selection: NoteSelection) => void;
  onVimMode?: (mode: VimMode) => void;
  /** ":w" and ":q" in Vim. */
  onVimCommand?: (command: "save" | "leave") => void;
}

export interface NoteEditor {
  /** The text exactly as it would be saved: what went in, plus what was typed. */
  text(): string;
  /** The lines of `text()` one after another, from the first one, which is a note's title: the rest is read only when asked for. */
  lines(): Iterable<string>;
  /** Opens another note: new text, caret at the start, nothing to undo. */
  setText(text: string): void;
  /**
   * Brings in another version of the same note, made from the text `from`. Only the lines that differ change;
   * the caret stays in its sentence and undo still takes back only what was typed here. It waits while a
   * keyboard composes a word or a selection is being dragged. Resolves false, changing nothing, when the text
   * is no longer `from` by then or a newer call took its place: merge again and call again.
   */
  applyVersion(next: string, from: string): Promise<boolean>;
  selection(): NoteSelection;
  select(from: number, to?: number): void;
  /** Types text over the selection, as one undo step. */
  insert(text: string): void;
  /** Puts an attached picture, by the file's own name, on a line of its own at the caret, or under the title. */
  insertPicture(name: string, description?: string): void;
  /** Starts a checklist item at the caret. */
  insertChecklist(): void;
  /** Puts an empty table of two columns at the caret. */
  insertTable(): void;
  /** Ticks or unticks the checklist item the caret is on. False when its line is no item. */
  toggleTick(): boolean;
  bold(): void;
  italic(): void;
  undo(): void;
  redo(): void;
  /** Opens Find. Its code loads on the first call. */
  openFind(): Promise<void>;
  setReadOnly(on: boolean): void;
  /** Switches Vim keys on or off. Their code loads the first time they are switched on. */
  setVim(on: boolean): Promise<void>;
  vimMode(): VimMode;
  /** Draws the pictures again, after `pictureUrl` would answer differently. */
  refreshPictures(): void;
  /** Redraw names after the surrounding page received a new roster. */
  refreshMentions?(): void;
  focus(): void;
  /** True while a keyboard is composing a word. */
  composing(): boolean;
  destroy(): void;
}
