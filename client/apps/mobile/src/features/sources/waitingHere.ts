// What was written on this phone for a source and has not reached it: answers, comments, canvas text and notes.
import { countWaiting, leavingWords } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { unsent } from "../../lib/unsent";
import { canvasesReadable, unsavedCanvases } from "../canvas/unsavedCanvases";
import { notes } from "../note/notes";
import { openNotes } from "../note/openNotes";

/** Notes count as canvases. whole: false when the phone could not read all it keeps, so more may wait. */
async function waitingHere(id: string) {
  const store = notes.of(id);
  const read = await Promise.all([unsent.readable(id), canvasesReadable(id), store.readable()]);
  const unsentNotes = (await store.list()).filter((n) => n.unsent).length;
  return { waiting: countWaiting(unsent.all(id), unsavedCanvases.count(id) + unsentNotes), whole: read.every(Boolean) };
}

/** True also while a page is open that may hold words it has not written down, and when the phone can't tell. */
export async function somethingWaits(id: string): Promise<boolean> {
  const { waiting, whole } = await waitingHere(id);
  return !whole || openNotes.any(id) || waiting.answers + waiting.comments + waiting.canvases + (waiting.forms ?? 0) > 0;
}

/** What leaving a source deletes from this phone, in words; empty when nothing waits. */
export async function lostHere(id: string, doing: Parameters<typeof leavingWords.lost>[1]): Promise<string> {
  const { waiting, whole } = await waitingHere(id);
  return [leavingWords.lost(waiting, doing, "phone"), whole ? "" : S.sources.unreadHere].filter(Boolean).join(" ");
}
