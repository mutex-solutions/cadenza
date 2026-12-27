// Deleting and renaming a note from its row in the library, while no page has it open. Both leave a note alone that is
// on its way to a source at that moment: it may arrive there, and the phone would not know.
import { PlainError } from "@cadenza/app-transport";
import type { Deleted, DraftText, NoteHold } from "@cadenza/app-state";
import type { NoteRecord, NoteStore } from "./store";

export const noteBusy = "This note is still being saved. Try again in a moment.";
const LEFT = "This note is no longer only on this phone. Look for it in the library.";
const SIGNED_OUT = "You signed out of this source, so the note can't come back.";

/** The source a note waits for, for what an earlier try to send it may have left there. */
interface WaitsFor {
  name: string;
  hold: (state: unknown) => { takeBack: NoteHold["takeBack"] };
  /** A hold that knows of nothing on the source: what a note goes on from that comes back after its Delete. */
  anew: (text: DraftText) => unknown;
  away: (e: unknown) => boolean;
}

interface RowDeps {
  store: NoteStore;
  /** Whether a page has the note open, or is still writing it. */
  open: (key: string) => boolean;
}

/** Runs f on the note as its row shows it. Whatever else changes its file meanwhile wins. */
async function onRow(key: string, d: RowDeps, f: (record: NoteRecord) => Promise<void>): Promise<void> {
  if (d.open(key) || d.store.busy(key)) throw new PlainError(noteBusy);
  await d.store.request(key, async () => {
    const record = await d.store.get(key);
    // Sent or moved meanwhile: it has another row by now.
    if (!record || (record.unsent === false && !record.closed)) throw new PlainError(LEFT);
    await f(record);
  });
}

/** Whether what was sent of the note is gone from its source now. A source that is away counts only when nobody knows of anything there. */
async function takenBack(record: NoteRecord, at: WaitsFor): Promise<boolean> {
  try {
    const left = await at.hold(record.state).takeBack();
    if (left === "something") throw new PlainError(`${at.name} has this note by now, so nothing was deleted. Open it to continue.`);
    return left === "nothing" || !!record.draftId;
  } catch (e) {
    if (!at.away(e)) throw e;
    if (record.draftId) throw new PlainError(`${at.name} has this note too and can't be reached now. Try again later.`, { cause: e });
    return false;
  }
}

/**
 * Deletes the note's file with everything in it, and what a try to send it left on its source. The undo puts the note
 * back as it was; `back` hears that it waits to be sent again.
 */
export async function deleteNote(key: string, title: string, d: RowDeps & { source?: WaitsFor; back?: () => void }): Promise<Deleted> {
  const { store, source } = d;
  const still = store.samePerson();
  let kept: NoteRecord | undefined;
  await onRow(key, d, async (record) => {
    const gone = source && record.state && !record.closed ? await takenBack(record, source) : false;
    if (!(await store.removeKept(record))) throw new PlainError(noteBusy);
    kept = gone ? { ...record, state: source?.anew(record.text), draftId: undefined } : record;
  });
  return {
    message: `Deleted “${title}”`,
    undo: async () => {
      if (!still()) throw new PlainError(SIGNED_OUT);
      if (kept && !(await store.get(key))) await store.put(kept);
      d.back?.();
      return `“${title}” is back`;
    },
  };
}

/** Gives the note another first line, as writing it there does. Gives how to undo it. */
export async function renameNote(key: string, title: string, d: RowDeps & { now: () => number }): Promise<() => Promise<void>> {
  let before = "";
  await onRow(key, d, async (record) => {
    before = record.text.title;
    if (!(await d.store.replace(record, { ...record, text: { ...record.text, title }, updatedAt: d.now() })))
      throw new PlainError(noteBusy);
  });
  return () =>
    onRow(key, d, async (record) => {
      // Written in since, its first line is the person's own.
      if (record.text.title === title) await d.store.replace(record, { ...record, text: { ...record.text, title: before } });
    });
}
