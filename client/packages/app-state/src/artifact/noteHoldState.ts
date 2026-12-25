// What an editor's hold on a note gives, and what it asks to have stored on the device to go on from later.
import type { DraftText } from "./draftTexts.ts";
import type { NoteStrip } from "./noteWords.ts";

/** What to store beside text kept on the device, to go on from it later. */
export interface NoteHoldState {
  artifactId?: string;
  draftId?: string;
  newId: string;
  revision: number;
  baseVersion: number;
  /** The last text the server confirmed to this editor. */
  base: DraftText;
  /** A text whose save got no answer: it may be on the server, and then it is this editor's own. */
  unanswered?: DraftText;
  ahead?: Ahead;
  onlyYou?: boolean;
}

/**
 * The other side's text is brought in, but the editor doesn't show it yet: the save of it failed, or the editor waits.
 * What the editor has was made from `from`; `text` is the same with the other side's lines.
 */
export interface Ahead {
  from: DraftText;
  text: DraftText;
  strip?: NoteStrip;
  unkept?: boolean;
}

/** A draft from before notes saved themselves, on a note: private text agents have not seen. */
export interface OldDraft {
  text: DraftText;
  updatedAt: number;
}

export interface NoteSaved {
  /** What the server has now. When it is not what was given, the editor takes it. */
  text: DraftText;
  /** Lines of both were changed, and mine stayed. */
  strip?: NoteStrip;
  /** No version holds the other side's lines in it: where more was typed over them meanwhile, both stay. */
  unkept?: boolean;
}

/** An older app's private draft is on the note: the person chooses before anything is saved (old). */
export class NoteWaits extends Error {
  /** text is mine with the note's latest version brought in: the editor shows it while the choice is open. */
  constructor(
    readonly text?: DraftText,
    message = "An earlier draft of this note waits for your choice.",
  ) {
    super(message);
    this.name = "NoteWaits";
  }
}
