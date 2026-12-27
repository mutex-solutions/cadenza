import type { PictureSource } from "./types.ts";
// What the page around the editor sets once and the parts of the editor read from its state.
import type { NoteEditorOptions } from "./types.ts";
import { Facet } from "@codemirror/state";

export interface NoteConfig {
  /** The first line is the note's title: drawn big, never read as Markdown. */
  titleLine: boolean;
  mentions?: NoteEditorOptions["mentions"];
  /** The address to draw an attached picture from, or null for a name that is not attached. */
  pictureUrl: (name: string) => PictureSource | null;
  /** Says a sentence to a screen reader without moving its place. */
  announce: (sentence: string) => void;
}

const NONE: NoteConfig = { titleLine: false, pictureUrl: () => null, announce: () => {} };

export const noteConfig = Facet.define<NoteConfig, NoteConfig>({ combine: (values) => values[0] ?? NONE });
