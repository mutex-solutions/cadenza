// What a note's saving and its page know of each other: what the page shows, and the editor as saving needs it.
import type { NoteStrip, OldDraft } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";

export interface NoteView {
  /** kept: this browser has it, and it goes to the server after a longer pause or is on its way for some seconds. */
  status: "saved" | "saving" | "kept" | "failed";
  strip?: NoteStrip;
  old?: OldDraft;
  artifactId?: string;
  /** What is being written, once the server has it. */
  draftId?: string;
  version: number;
  files: FileRef[];
  /** Why the last save failed. */
  error?: unknown;
  /** It was deleted somewhere else, and nothing was written since. */
  deleted: boolean;
  needsSave?: boolean;
}

/** The editor as saving needs it: the title is its first line. */
export interface NotePaper {
  text(): { title: string; body: string };
  /** Brings in another text made from `from`; false when the person typed on meanwhile. */
  apply(next: { title: string; body: string }, from: { title: string; body: string }): Promise<boolean>;
  setReadOnly(on: boolean): void;
}
