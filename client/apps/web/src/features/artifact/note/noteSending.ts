// Sending canvas text that closed pages left in this browser, each as its own editor would have sent it.
import {
  isRefused,
  nextTryIn,
  NoteClosed,
  NoteHold,
  NoteWaits,
  readVersion,
  serverHas,
  unsavedWords,
  whileSignedIn,
  type DraftText,
  type NoteHoldState,
} from "@cadenza/app-state";
import { ApiError, type Client, PlainError, steadyNow } from "@cadenza/app-transport";
import type { DraftInput, DraftOutput, PublishDraftQuery } from "@cadenza/app-transport/api";
import { dropUnsentNote, forgottenMark, keepUnsentNote, unsentNote, unsentNotes } from "../../../app/keptNotes.ts";
import { cameIn } from "../../../app/kept.ts";
import { behind, HOME, isAnother, noteServer, servers } from "../../../app/unsentWords.ts";
import { keepTold } from "./toldHere.ts";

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

/** Check this page, not the server another tab may already have recorded. */
export async function stillHere(client: Client, scope: string, note = false): Promise<boolean> {
  const owner = scope === HOME && cameIn.get(client);
  const me = owner ? await client.call("me") : undefined;
  if (me && me.owner_id !== owner) return false;
  const version = me ? undefined : await readVersion(client);
  // An older source would publish instead of keeping: also when it became that one while the note was open.
  if (note && scope !== HOME && !version?.features?.includes("notes")) return false;
  const id = (me ?? version)?.server_id;
  if (behind(scope, id)) return false;
  if (!servers.get(scope)) noteServer(scope, id);
  return true;
}

/** The client for text of whoever is signed in now: it asks nothing more once they signed out. */
export function untilForgotten(client: Client, scope: string, mark = forgottenMark(scope)): Client {
  const own = whileSignedIn(client, () => forgottenMark(scope) === mark);
  let created: DraftOutput | undefined;
  const call: Client["call"] = async (...args) => {
    const [name, options] = args;
    // On hide there is no time for a read. Only a bodyless keep of this editor's own already acknowledged
    // new draft can go in that case. The server must have that exact random draft id and revision.
    // The immediate keep can start at pagehide, before visibility changes.
    const leaving = options?.keepalive && "skipProbe" in options && options.skipProbe;
    if (name === "draft-publish" && created && (leaving || document.visibilityState === "hidden")) {
      const { params, query } = options as { params: { id: string }; query?: PublishDraftQuery };
      const id = servers.get(scope)?.split(" ")[1];
      if (!isAnother(scope, id) && query?.keep && params.id === created.id && query.revision === created.revision) return own.call(...args);
    }
    if (name === "draft-save" || name === "note-save" || name === "draft-publish") {
      if (forgottenMark(scope) !== mark || !(await stillHere(client, scope, true))) throw new PlainError("What you typed isn't saved yet.");
    }
    // Check the editor's own mark after waiting: the page could have changed servers in the meantime.
    const result = await own.call(...args);
    if (name === "draft-save") {
      const saved = result as DraftOutput;
      const input = options?.body as DraftInput;
      created = !saved.artifact_id && (input.new_id === saved.id || created?.id === saved.id) ? saved : undefined;
    }
    return result;
  };
  return { ...own, call };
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
  hold.unseen = true;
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
  // No page showed what met: the note says it when it opens next.
  if (hold.told.snapshot().missed !== undefined) keepTold(hold);
}

/**
 * Sends the text that closed tabs left in this browser, each as its own editor would have. What a living tab holds
 * is left to it. Returns how many are still waiting; `say` hears once of each the server refuses, for that one waits
 * for the person. @internal Exported for its tests.
 */
export function sendUnsentNotes(client: Client, scope: string, note?: string, say?: (message: string) => void): Promise<number> {
  const active = passes.get(scope) ?? new Set<Promise<number>>();
  passes.set(scope, active);
  const pass = sendKept(client, scope, note, say).finally(() => {
    active.delete(pass);
    if (!active.size) passes.delete(scope);
  });
  active.add(pass);
  return pass;
}

/** Only passes for the editor's source can hold its text. */
const passes = new Map<string, Set<Promise<number>>>();
export const sendingEnded = (scope: string): Promise<unknown> => Promise.allSettled(passes.get(scope) ?? []);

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

/** An older source without notes would publish instead of saving. Each write still checks its own server. */
export async function sendSourceNotes(client: Client, sources: Sources, id: string, say?: (message: string) => void) {
  if (id !== HOME && !sources.getState().sources.some(({ source }) => source.id === id)) return;
  const target = id === HOME ? client : sources.scope(id)?.client;
  if (!target || !unsentNotes(id).length) return;
  if (!limited(target)) {
    const ready = id === HOME ? await stillHere(target, id).catch(() => false) : await serverHas(target, "notes");
    if (ready) await sendUnsentNotes(target, id, undefined, say);
  }
  const until = deadlines.get(target);
  if (until && until > steadyNow()) return { until };
}

/** @internal One pass over all sources for tests. */
export async function sendAllUnsentNotes(client: Client, sources: Sources) {
  const ids = [HOME, ...sources.getState().sources.map(({ source }) => source.id)];
  await Promise.all(ids.map((id) => sendSourceNotes(client, sources, id)));
}

/** Which note a kept text belongs to. */
export const noteKey = (state: NoteHoldState) => (state.artifactId ? `a:${state.artifactId}` : `d:${state.draftId ?? state.newId}`);
