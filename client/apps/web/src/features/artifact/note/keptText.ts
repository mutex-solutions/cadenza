// Where one open editor keeps its unsent text in this browser.
import { dropUnsentNote, keepUnsentNote, takeUnsentNote, unsentNote, type UnsentNote } from "../../../app/keptNotes.ts";
import { tabLocks, type KeptNote } from "./noteSending.ts";
import { editorId, type NoteStart } from "./noteStart.ts";

export class KeptText {
  /** The editor's name in this browser's storage, and what this page last read or wrote there. */
  private editor: string;
  private stored: string | undefined;
  /** Without locks: how many writes this editor has named, and what their names start with. */
  private writes = 0;
  private readonly own: string;
  private readonly place: string;
  private readonly mark: string;

  constructor({ editor, stored, place, mark }: NoteStart) {
    this.editor = editor;
    this.stored = stored;
    this.place = place;
    this.mark = mark;
    // A text taken up here may still be another page's too, which goes on under that name.
    this.own = stored === undefined ? editor : editorId();
  }

  /** Without locks the outbox of another tab can close the very text this page is about to replace. True once when it did. */
  closedElsewhere(): boolean {
    if (!this.stored || tabLocks()) return false;
    const now = unsentNote<KeptNote>(this.place, this.editor);
    if (!now?.entry.kept.closed || now.stored === this.stored) return false;
    this.stored = now.stored;
    return true;
  }

  /** False when the browser has no room or storage for it. */
  keep(entry: UnsentNote<KeptNote>): boolean {
    const stored = tabLocks() ? keepUnsentNote(this.editor, entry, this.mark) : this.keepApart(entry);
    this.stored = stored ?? this.stored;
    return stored !== undefined;
  }

  /** The server has it. */
  drop(): void {
    dropUnsentNote(this.place, this.editor, this.stored);
  }

  /** Forgets it. Gives how to keep it again. */
  take(): () => void {
    return takeUnsentNote(this.place, this.editor, this.mark);
  }

  /**
   * Without locks another page may go on from the same stored text, or be about to remove it as sent. So a name is
   * written once: what is removed under it is never newer than what was read. The one before goes after this one is
   * there. No room for both is not kept: in the place of the one before, it could go as that one is sent.
   */
  private keepApart(entry: UnsentNote<KeptNote>): string | undefined {
    const name = `${this.own}.${++this.writes}`;
    const stored = keepUnsentNote(name, entry, this.mark);
    if (stored === undefined) return undefined;
    dropUnsentNote(this.place, this.editor, this.stored);
    this.editor = name;
    return stored;
  }
}
