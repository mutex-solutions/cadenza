// Which kept drawings are for a note. Apart from the drawing code: the library lists them and loads none of it.
import { drawingPlaced } from "@cadenza/app-state/web";
import type { FileRef } from "@cadenza/app-transport/api";
import { words } from "../../../app/unsentStore.ts";
import { onUnsaved } from "../../../app/unsentWords.ts";

/** Calls f when a drawing is kept or forgotten, in any tab. Returns the unsubscribe. */
export function onKeptDrawings(f: () => void): () => void {
  const elsewhere = (e: StorageEvent) => (!e.key || e.key.includes("/drawing/")) && f();
  const off = onUnsaved(f);
  window.addEventListener("storage", elsewhere);
  return () => {
    off();
    window.removeEventListener("storage", elsewhere);
  };
}

/** What a new drawing for a note is kept under, by the id the note had then: its draft's, or its own once it has a version. */
const IN_NOTE = "insert/";
export const inNote = (note: string) => IN_NOTE + note;
export const noteOf = (key: string) => (key.startsWith(IN_NOTE) ? key.slice(IN_NOTE.length) : undefined);

/** What a changed drawing of a note is kept under when its place is gone from the text: nothing beside it can offer it. */
export function withoutPlace(source: string, note: string, files: readonly FileRef[], body: string): string | undefined {
  const own = `${note}/`;
  return words
    .all(source, "drawing")
    .map(([key]) => key)
    .find((key) => key.startsWith(own) && !drawingPlaced(key.slice(own.length), files, body));
}
