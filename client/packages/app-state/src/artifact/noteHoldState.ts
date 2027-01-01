// What an editor's hold on a note gives, and what it asks to have stored on the device to go on from later.
import { PlainError } from "@cadenza/app-transport";
import type { DraftText } from "./draftTexts.ts";
import type { NoteOwner } from "./memberNote.ts";
import type { ToldState } from "./noteTold.ts";
import type { NoteStrip } from "./noteWords.ts";

/** What to store beside text kept on the device, to go on from it later. */
export interface NoteHoldState extends ToldState {
  artifactId?: string;
  draftId?: string;
  newId: string;
  revision: number;
  baseVersion: number;
  /** The last text the server confirmed to this editor. */
  base: DraftText;
  /** While that is a text saved here and not one that was read: the latest version then. */
  savedOn?: number;
  /** The text of the last save that got no answer: it may be on the server, and then it is this editor's own. */
  unanswered?: DraftText;
  /** The first of several such saves, when that was another text. */
  unansweredFirst?: DraftText;
  /** Marks of such texts that are neither: of those tried in between, and of one that was next to go. */
  tried?: string[];
  ahead?: Ahead;
  onlyYou?: boolean;
  /** Whose note it is, when it is somebody else's: then its text goes as a version, never as a draft. */
  member?: NoteOwner;
}

/**
 * What this hold has and the editor doesn't show yet. The editor's text was made from `from`; `text` is the same with
 * the other side's lines.
 */
export interface Ahead {
  from: DraftText;
  text: DraftText;
  strip?: NoteStrip;
  /** What to say if lines typed since turn out to be the ones the other side changed. */
  other?: NoteStrip;
  /** No version holds the other side's lines in it: where more was typed over them meanwhile, both stay. */
  unkept?: boolean;
}

/** The editor's text with everything of the other side in it, and what is to be known of that until it is shown. */
export type Full = Omit<Ahead, "from">;

/** same: it is the server's text. */
export type Met = Full & { same: boolean };

/** A merge after an earlier one: what isn't shown of either stays known. */
export function both(full: Full, met: Met): Full {
  return { text: met.text, strip: met.strip ?? full.strip, other: met.other ?? full.other, unkept: full.unkept || met.unkept };
}

/** A draft from before notes saved themselves, on a note: private text agents have not seen. */
export interface OldDraft {
  text: DraftText;
  updatedAt: number;
}

export interface NoteSaved {
  /** What the server has now. When it is not what was given, show brings it into the editor. */
  text: DraftText;
  /** Lines of both were changed, and mine stayed. */
  strip?: NoteStrip;
}

/** An older app's private draft is on the note: the person chooses before anything is saved (old). */
export class NoteWaits extends PlainError {
  /** text is mine with the note's latest version brought in: the editor shows it while the choice is open. */
  constructor(
    readonly text?: DraftText,
    message = "An earlier draft of this note needs your choice.",
  ) {
    super(message);
    this.name = "NoteWaits";
  }
}
