// Sending canvas text that closed pages left in this browser, each as its own editor would have sent it.
import {
  isRefused,
  nextTryIn,
  NoteClosed,
  NoteHold,
  NoteWaits,
  serverHas,
  unsavedWords,
  whileSignedIn,
  type DraftText,
  type NoteHoldState,
} from "@cadenza/app-state";
import { ApiError, type Client, PlainError, steadyNow } from "@cadenza/app-transport";
import { dropUnsentNote, forgottenMark, keepUnsentNote, unsentNote, unsentNotes } from "../../../app/keptNotes.ts";

/** What is kept in the browser for one editor. */
export interface KeptNote {
  text: DraftText;
  state: NoteHoldState;
  /** The server refused it, so the note takes nothing from you any more: the text waits for you to copy it, or to press Save. */
  closed?: boolean;
}

/** Why a save fails once the note is gone from the server. */
export class DeletedElsewhere extends PlainError {
  override message = "This note was deleted somewhere else. What you write now becomes a new note.";
}

/** Refused only because the owner writes in the note now. */
export const isWriting = (e: unknown): boolean => e instanceof ApiError && e.reason === "writing";

/** Web Locks, which let one tab hold an editor's place. A page over plain HTTP has none. */
export const tabLocks = () => (typeof navigator === "undefined" ? undefined : (navigator.locks as LockManager | undefined));

/**
 * Holds an editor's place among the tabs: while it is held, no other tab sends this editor's kept text. wait: for so
 * many milliseconds when another tab holds it now.
 */
export async function claim(editor: string, wait = 0): Promise<(() => void) | null> {
  const locks = tabLocks();
  if (!locks) return () => undefined;
  const enough = new AbortController();
  const timer = wait ? setTimeout(() => enough.abort(), wait) : undefined;
  const how = wait ? { signal: enough.signal } : { ifAvailable: true };
  return new Promise((got) => {
    const asked = locks.request(`cadenza.note.${editor}`, how, (lock) => {
      clearTimeout(timer);
      if (!lock) return got(null);
      return new Promise<void>((release) => got(release));
    });
    asked.catch(() => got(null));
  });
}

/** The client for text of whoever is signed in now: it asks nothing more once they signed out. */
export function untilForgotten(client: Client, scope: string, mark = forgottenMark(scope)): Client {
  return whileSignedIn(client, () => forgottenMark(scope) === mark);
}

// A new pass (including a reconnect) must not ask this source again before its deadline.
const deadlines = new WeakMap<Client, number>();
const limited = (client: Client) => (deadlines.get(client) ?? 0) > steadyNow();

/**
 * Sends one editor's kept text as it is now, and forgets just that. The caller has claimed the editor. Throws when the
 * server can't be reached; the text stays kept.
 */
export async function send(client: Client, scope: string, editor: string): Promise<void> {
  if (limited(client)) return;
  try {
    await sendOne(client, scope, editor);
  } catch (e) {
    if (e instanceof ApiError && e.rateLimited) deadlines.set(client, steadyNow() + nextTryIn(e, 1000));
    throw e;
  }
}

async function sendOne(client: Client, scope: string, editor: string): Promise<void> {
  const own = untilForgotten(client, scope);
  const now = unsentNote<KeptNote>(scope, editor);
  // Another tab may have learned of a refusal while this pass waited for the editor.
  if (!now || now.entry.kept.closed) return;
  const { text, state } = now.entry.kept;
  const hold = NoteHold.from(own, state);
  try {
    await hold.save(text);
  } catch (e) {
    // Only a refusal closes a text. That a save was on its way says nothing: it may have arrived, or wait for the owner.
    if (state.member && e instanceof NoteClosed && unsentNote(scope, editor)?.stored === now.stored)
      keepUnsentNote(editor, { ...now.entry, kept: { ...now.entry.kept, closed: true } });
    throw e;
  }
  dropUnsentNote(scope, editor, now.stored);
  await hold.keep();
}

/**
 * Sends the text that closed tabs left in this browser, each as its own editor would have. What a living tab holds
 * is left to it. Returns how many are still waiting; `say` hears once of each the server refuses, for that one waits
 * for the person. @internal Exported for its tests.
 */
export function sendUnsentNotes(client: Client, scope: string, note?: string, say?: (message: string) => void): Promise<number> {
  const pass = sendKept(client, scope, note, say).finally(() => passes.delete(pass));
  passes.add(pass);
  return pass;
}

/** The passes of this page that are sending now. */
const passes = new Set<Promise<number>>();

/** When this page's own sending has ended: until then it holds the places of the texts it sends. */
export const sendingEnded = (): Promise<unknown> => Promise.allSettled([...passes]);

async function sendKept(client: Client, scope: string, note?: string, say?: (message: string) => void): Promise<number> {
  let left = 0;
  const mark = forgottenMark(scope);
  for (const { editor, entry } of unsentNotes<KeptNote>(scope)) {
    if (limited(client)) return left + 1;
    // Signed out meanwhile: this text is not for whoever is signed in now.
    if (forgottenMark(scope) !== mark) return 0;
    // Closed to the person: were they let in again, it would be published by surprise. Only Save can send it.
    if (entry.kept.closed || (note && entry.note !== note) || named.has(editorOf(editor))) continue;
    const release = await claim(editor);
    if (!release) continue;
    try {
      await send(client, scope, editor);
    } catch (e) {
      if (e instanceof ApiError && e.rateLimited) return left + 1;
      if (!(e instanceof NoteWaits)) left++;
      if (say && isRefused(e) && !named.has(editorOf(editor))) {
        named.add(editorOf(editor));
        const { kept } = unsentNote<KeptNote>(scope, editor)?.entry ?? entry;
        say(unsavedWords.refused(kept.text.title, isNew(kept), e));
      }
    } finally {
      release();
    }
  }
  return left;
}

/** The kept texts this page told the person about, by their editor. */
const named = new Set<string>();

/** Whose text it is, when an editor gives each of its writes a name: "<editor>.<write>". */
const editorOf = (name: string) => name.replace(/\..*/, "");

/** A note the server never took: it has neither a canvas nor a draft there. */
export const isNew = (kept: KeptNote) => !kept.state.artifactId && !kept.state.draftId;

/** Other sources, as sending needs them. */
interface Sources {
  getState(): { sources: { source: { id: string } }[] };
  scope(id: string): { client: Client } | undefined;
}

/** The same for this server and every other source that is signed in and has notes: an older one would publish. */
export async function sendAllUnsentNotes(client: Client, sources: Sources, say?: (message: string) => void) {
  let until = Infinity;
  let other = false;
  async function pass(id: string, target: Client) {
    if (!unsentNotes(id).length) return;
    if (!limited(target) && (id === "home" || (await serverHas(target, "notes")))) await sendUnsentNotes(target, id, undefined, say);
    const deadline = deadlines.get(target);
    if (deadline && deadline > steadyNow()) until = Math.min(until, deadline);
    else if (unsentNotes(id).length) other = true;
  }
  await pass("home", client);
  for (const { source } of sources.getState().sources) {
    const scope = sources.scope(source.id);
    if (scope) await pass(source.id, scope.client);
  }
  return Number.isFinite(until) ? { until, other } : undefined;
}

/** Which note a kept text belongs to. */
export const noteKey = (state: NoteHoldState) => (state.artifactId ? `a:${state.artifactId}` : `d:${state.draftId ?? state.newId}`);
