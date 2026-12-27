// Which kept drawings are for a note. Apart from the drawing code: the library lists them and loads none of it.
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
