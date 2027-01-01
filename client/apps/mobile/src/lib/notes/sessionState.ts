// The open note's state, its link to a source and the resources its session needs.
import type { DraftText, NoteEditorText, NoteOwner, NoteSaved, NoteStrip } from "@cadenza/app-state";
import type { NoteRecord, NoteStore } from "./store";

/** tooLong: the source refused the text for its length, so the same one is not sent again. */
type NoteStatus = "saved" | "saving" | "onPhone" | "failed" | "tooLong";

/** An earlier private draft of the note, from an app before notes saved themselves. */
interface OldDraft {
  text: DraftText;
  updatedAt: number;
}

/** The note on its source, as a session uses it (NoteHold of @cadenza/app-state). */
export interface NoteLink {
  checkAccess?(): Promise<void>;
  /** mine: the text the editor's was made from, when it shows one already. */
  open(mine?: DraftText): Promise<{ text: DraftText; version: number; old?: OldDraft }>;
  save(mine: DraftText): Promise<NoteSaved>;
  /** send: false brings in what is new and sends nothing. */
  refresh(mine: DraftText, send?: boolean): Promise<NoteSaved>;
  /** The person had before them what was said about this version; 0 when that named none. */
  seen?(version: number | undefined): void;
  /** Brings what these gave into the editor. Until it is shown, the snapshot has it and every save brings it along. */
  show(editor: NoteEditorText): Promise<{ shown: boolean; strip?: NoteStrip }>;
  keep(): Promise<void>;
  isAbout(e: { thread?: string; ref?: string }): boolean;
  /** The earlier draft becomes the note's text, with `mine`, what was typed and not sent, brought into it. */
  useOld(mine: DraftText): Promise<DraftText>;
  /** The earlier draft goes. Gives the text to go on with: `mine`, with what was written elsewhere meanwhile. */
  discardOld(mine: DraftText): Promise<DraftText>;
  /** Whether the source has just this text: a choice may give one that is still to be sent. */
  has(text: DraftText): boolean;
  readonly artifactId: string | undefined;
  /** Whose note it is, when it is somebody else's; known once it was read. */
  readonly owner?: NoteOwner;
  /** How a new note starts: Only you, or by the access level. */
  readonly startsOnlyYou?: boolean;
  readonly version: number;
  /** An earlier draft that waits for the person's choice. */
  readonly old?: OldDraft;
  /**
   * The hold as it is kept in the file; `draftId` is the server's id of the text, once it has one. `next` is the text
   * that goes out next: after a close in the middle it may have arrived.
   */
  snapshot(next?: DraftText): object & { draftId?: string };
}

export interface SessionState {
  /** False until there is a text to show: an empty page is never shown in place of a note that didn't load. */
  loaded: boolean;
  text: DraftText;
  status: NoteStatus;
  /** Why the note is not saved or could not be opened. */
  error?: string;
  strip?: NoteStrip;
  /** The person has to choose what happens to an earlier draft; typing waits. */
  old?: OldDraft;
  artifactId?: string;
  version: number;
  /** Whose note it is, when it is somebody else's: its title is not yours to change. */
  owner?: NoteOwner;
  /** Its owner no longer shares it: what is written stays on this phone. */
  closed?: NoteRecord["closed"];
}

export interface SessionDeps {
  store: NoteStore;
  key: string;
  /** Absent for a note of this phone only. */
  link?: NoteLink;
  /** The note's file, when the phone has one. */
  record?: NoteRecord;
  /** True when the link was made from the file's state: it reads with refresh, not open. */
  resumed?: boolean;
  /** Brings a text into the editor that was made from `from`. False when the person typed on meanwhile. */
  apply: (next: DraftText, from: DraftText) => Promise<boolean>;
  merge: (base: DraftText, mine: DraftText, theirs: DraftText) => { text: DraftText };
  /**
   * Set for an error that says an earlier draft appeared and waits for the person's choice; `text` is then what was
   * typed, with the note's latest version brought in.
   */
  waits?: (e: unknown) => { text?: DraftText } | undefined;
  /** Whether an error says that the note is no longer on its source. */
  deleted?: (e: unknown) => boolean;
  /** Whether an error says that its owner no longer shares the note. */
  closed?: (e: unknown) => NoteRecord["closed"];
  /** Whether an error says that its owner is writing in the note now: their text goes first. */
  writing?: (e: unknown) => boolean;
  /** Whether an error says that the source can't be reached now. */
  away: (e: unknown) => boolean;
  /** Whether an error says that the text is too long to save. */
  tooLong?: (e: unknown) => boolean;
  errorText: (e: unknown) => string;
  now: () => number;
  setTimer: (f: () => void, ms: number) => unknown;
  clearTimer: (t: unknown) => void;
  onChange: (state: SessionState) => void;
}
