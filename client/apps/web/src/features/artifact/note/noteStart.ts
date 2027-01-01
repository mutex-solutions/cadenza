// Where a note page starts: from the text this browser kept, or the server's.
import { isRefused, NoteHold, noteOwner, type DraftText } from "@cadenza/app-state";
import { findDraft } from "@cadenza/app-state/web";
import type { Client } from "@cadenza/app-transport";
import { forgottenMark, unsentNote, unsentNotes } from "../../../app/keptNotes.ts";
import { signInAt } from "../../../app/unsentWords.ts";
import { claim, isNew, send, sendingEnded, tabLocks, untilForgotten, type KeptNote } from "./noteSending.ts";
import { keepTold, knowTold } from "./toldHere.ts";

/** An id of this browser's own. Not randomUUID: a page over plain HTTP has none. */
export function editorId(): string {
  return Array.from(globalThis.crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
}

export interface NoteStart {
  hold: NoteHold;
  text: DraftText;
  /** The text is from this browser and the server may not have it. */
  unsent: boolean;
  closed?: boolean;
  editor: string;
  release: () => void;
  /** Whether the kept text was forgotten since (sign-out): then this editor neither stores nor sends. */
  mark: string;
  /** Where this editor keeps writing, even if the page reconnects to another server. */
  place: string;
  owner?: string;
  /** What this browser had stored for the editor. */
  stored?: string;
}

const editorPlace = (scope: string, mark: string) => `${scope}|${signInAt(mark).split("|")[1] ?? ""}`;

/** Goes on from an editor's kept text as it is now; the caller has claimed the editor. */
function goOn(client: Client, scope: string, editor: string, release: () => void, mark: string): NoteStart | undefined {
  const now = unsentNote<KeptNote>(scope, editor);
  if (!now) return undefined;
  const { kept, owner } = now.entry;
  const hold = knowTold(NoteHold.from(untilForgotten(client, scope, mark), kept.state));
  return {
    hold,
    text: kept.text,
    unsent: true,
    closed: kept.closed,
    editor,
    release,
    mark,
    place: editorPlace(scope, mark),
    owner,
    stored: now.stored,
  };
}

/** How long a reloaded page waits for a tab that is sending its note just now. */
const SENDING_MS = 4_000;

/**
 * Where a note page starts: the newest text this browser kept for the note, else the server's. Older kept texts of
 * the same note are sent first, so they are merged in and not lost.
 */
export async function startNote(
  client: Client,
  scope: string,
  /** newId: the note a page at New note was writing before it was loaded again. */
  { newId, ...at }: { artifactId?: string; draftId?: string; onlyYou?: boolean; newId?: string },
  makeId: () => string = editorId,
): Promise<NoteStart> {
  const mark = forgottenMark(scope);
  const known = at.draftId ?? newId;
  const key = at.artifactId ? `a:${at.artifactId}` : known ? `d:${known}` : undefined;
  // The app sends kept texts as it starts, and holds their places meanwhile.
  if (newId) await sendingEnded(scope);
  if (key) {
    const mine: { editor: string; release: () => void }[] = [];
    for (const { editor, entry } of unsentNotes<KeptNote>(scope)) {
      if (entry.note !== key) continue;
      const release = await claim(editor, newId ? SENDING_MS : 0);
      if (release) mine.push({ editor, release });
    }
    const newest = mine.pop();
    for (const older of mine) {
      await send(client, scope, older.editor).catch(() => undefined);
      older.release();
    }
    const again = newest && goOn(client, scope, newest.editor, newest.release, mark);
    if (again) return again;
    // Without locks an open page stores on meanwhile, each time under another name.
    const moved = newest && !tabLocks() && unsentNotes<KeptNote>(scope).findLast(({ entry }) => entry.note === key);
    const latest = moved && goOn(client, scope, moved.editor, newest.release, mark);
    if (latest) return latest;
    newest?.release();
  }
  if (newId) at.draftId = (await findDraft(client, newId))?.id;
  if (!at.artifactId && !at.draftId) {
    const again = await refusedNewNote(client, scope, mark);
    if (again) return again;
  }
  // Known before a letter is typed: what is written in somebody else's note must never become a draft of one's own.
  const member = at.artifactId ? await noteOwner(client, at.artifactId) : undefined;
  const hold = knowTold(new NoteHold(untilForgotten(client, scope, mark), { ...at, member }));
  // Whose text it will be, on another source. Not knowing it doesn't keep the page from opening.
  const who =
    scope === "home"
      ? undefined
      : client.call("me").then(
          (me) => me.owner_id,
          () => undefined,
        );
  const { text } = await hold.open();
  keepTold(hold);
  const owner = await who;
  const editor = makeId();
  return {
    hold,
    text,
    unsent: false,
    editor,
    release: (await claim(editor)) ?? (() => undefined),
    mark,
    place: editorPlace(scope, mark),
    owner,
  };
}

/**
 * A new note opens. New notes that closed tabs left here are sent first. One the server refuses, say for a title
 * that is too long, is the note that opens: the person changes it, or it would wait here unseen.
 */
async function refusedNewNote(client: Client, scope: string, mark: string): Promise<NoteStart | undefined> {
  // The app sends kept texts as it starts, and holds their places meanwhile.
  await sendingEnded(scope);
  for (const { editor, entry } of unsentNotes<KeptNote>(scope).reverse()) {
    if (!isNew(entry.kept)) continue;
    const release = await claim(editor);
    if (!release) continue;
    try {
      await send(client, scope, editor);
    } catch (e) {
      const again = isRefused(e) && goOn(client, scope, editor, release, mark);
      if (again) return again;
    }
    release();
  }
  return undefined;
}
