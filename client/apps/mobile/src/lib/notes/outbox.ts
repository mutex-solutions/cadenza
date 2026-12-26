// Sends the notes that wait on this phone to their source while none of them is open: what was written without a
// connection goes out when the source is back, also when the person never opens the note again.
import type { DraftText, NoteOwner } from "@cadenza/app-state";
import type { NoteRecord, NoteStore } from "./store";

/** The hold on one note, made again from its file (NoteHold fits). @internal Exported for its tests. */
export interface OutboxLink {
  readonly owner?: NoteOwner;
  readonly artifactId: string | undefined;
  save(mine: DraftText): Promise<{ text: DraftText }>;
  /** The text the save gave is the file's from here on. */
  shown(): void;
  keep(): Promise<void>;
  snapshot(next?: DraftText): object & { draftId?: string };
}

interface Outbox {
  /** The notes on screen: their page sends them. */
  open: (key: string) => boolean;
  link: (record: NoteRecord) => OutboxLink | undefined;
  /** Whether an error says that the source can't be reached now: the other notes would fail the same way. */
  away: (e: unknown) => boolean;
  /** Whether an error says that its owner no longer shares the note. */
  closed?: (e: unknown) => NoteRecord["closed"];
  refused?: (e: unknown) => void;
}

/**
 * Sends each unsent note of one source, oldest first, and has the source keep it as a version. A note the source
 * refuses, or one that waits for the person's choice, stays on the phone and holds up no other. Returns how many
 * went out.
 */
export async function sendWaiting(store: NoteStore, o: Outbox): Promise<number> {
  let sent = 0;
  const waiting = (await store.list()).filter((r) => r.unsent && !r.moving && !r.closed).sort((a, b) => a.updatedAt - b.updatedAt);
  for (const { key } of waiting) {
    try {
      await store.request(key, async () => {
        if (await sendOne(store, key, o)) sent++;
      });
    } catch (e) {
      if (o.away(e)) break;
      o.refused?.(e);
    }
  }
  return sent;
}

/** Every write here is to the file as this wrote or read it: one changed since, or opened, or deleted, is left alone. */
async function sendOne(store: NoteStore, key: string, o: Outbox): Promise<boolean> {
  const record = await store.get(key);
  if (!record?.unsent || record.closed || record.moving || o.open(key)) return false;
  const link = o.link(record);
  if (!link) return false;
  // Before it goes out: after a close in the middle the text may be on the source, and is the phone's own there.
  // A member save publishes immediately. If we cannot record its outcome, require Save on restart.
  const going: NoteRecord = { ...record, state: link.snapshot(record.text), closed: link.owner && true };
  if (!(await store.replace(record, going))) return false;
  const { text } = await link.save(record.text).catch(async (e: unknown) => {
    const closed = o.closed?.(e);
    if (closed || going.closed) await store.replace(going, { ...going, closed });
    throw e;
  });
  link.shown();
  const sent = (): NoteRecord => {
    const state = link.snapshot();
    return { ...going, closed: undefined, text, unsent: false, state, artifactId: link.artifactId, draftId: state.draftId };
  };
  const first = sent();
  if (!(await store.replace(going, first))) return false;
  await link.keep().catch(() => undefined);
  // The keep gives a new note its place in the library.
  await store.replace(first, sent());
  return true;
}
