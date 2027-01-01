// Reading the text a note has now, for the hold: its draft when that holds more than the latest version, else that.
import { PlainError, type Client } from "@cadenza/app-transport";
import type { NoteDraft, ThreadView } from "@cadenza/app-transport/api";
import { isGone, latestOf, sameBodyAndFiles, type DraftText } from "./draftTexts.ts";
import { arrivedSave, NoteClosed, type NoteOwner } from "./memberNote.ts";
import { writersOf } from "./authors.ts";
import { fileSaid } from "./keptFiles.ts";
import { lostLines } from "./noteEdits.ts";
import { filePlaced } from "./noteFiles.ts";
import { bothChanged } from "./noteMerge.ts";
import { othersWrote } from "./noteTold.ts";
import { mergeStrip } from "./noteWords.ts";
import { triedBody, wasTried } from "./noteSave.ts";
import type { NoteHoldState, OldDraft } from "./noteHoldState.ts";
import { withoutBorrowedTitle } from "./noteTitle.ts";

/** How often one read starts over. */
const TRIES = 6;

/** An older app's private draft on the note. */
export type WaitingDraft = OldDraft & { id: string; revision: number };

export interface NoteNow {
  theirs: DraftText;
  old?: WaitingDraft;
  draft?: NoteDraft;
  version: number;
  view: ThreadView;
}

/** isHere: whether the draft is the reader's own, as it last saved it; then its text, `base`, isn't read again. */
export async function readNote(
  client: Client,
  id: string,
  base: DraftText,
  isHere: (now: NoteNow) => boolean,
  member?: NoteOwner,
): Promise<NoteNow> {
  for (let tries = 0; ; tries++) {
    const view = await client.call("thread-view", { params: { id } }).catch((e: unknown) => {
      if (member && isGone(e)) throw new NoteClosed(member);
      throw e;
    });
    const latest = latestOf(view);
    // An invited person sees only versions and cannot rename the note.
    if (member) return { theirs: latest.text, version: latest.version, view };
    const { draft } = view;
    const theirs = withoutBorrowedTitle(latest.text, base, latest.by?.kind === "owner", view.titled);
    const now: NoteNow = { theirs, draft, version: latest.version, view };
    if (!draft || (draft.live && !draft.dirty) || isHere(now)) return now;
    const d = await client.call("draft", { params: { id: draft.id } }).catch((e: unknown) => {
      if (tries < TRIES && isGone(e)) return undefined;
      throw e;
    });
    // Saved between the two answers, perhaps as a private draft: the two are never mixed, both are read again.
    if (d?.revision === draft.revision && !!d.live === !!draft.live) {
      const text = { title: d.title, body: d.body, files: d.files };
      if (draft.live) return { ...now, theirs: text };
      return { ...now, old: { id: d.id, revision: d.revision, updatedAt: d.updated_at, text } };
    }
    if (tries >= TRIES) throw new PlainError("This note is being changed right now. Try again in a moment.");
  }
}

/** Whether an editor that last saved or read this draft, or without one this version, has the note as it is now. */
export function isAt({ draft, version }: NoteNow, id: string | undefined, revision: number, at: number): boolean {
  if (draft) return draft.id === id && draft.revision === revision;
  return !id && version === at;
}

/** Whether an event is about the note with this canvas, or without one about this draft. theirs: it is somebody else's note. */
export const names = (e: { thread?: string; ref?: string }, canvas: string | undefined, draft: string, theirs: boolean): boolean =>
  canvas ? e.thread === canvas || (theirs && e.ref === canvas) : !!e.ref && e.ref === draft;

/** Whether the live draft's text is in no version yet: then nothing but the draft holds it. */
export const isUnkept = ({ draft }: NoteNow): boolean => !!draft?.live && !!draft.dirty;

/**
 * The text of a save that got no answer, when a version the owner made after this one has its body and its files, by name
 * and hash: so it arrived. The same line in any other text may be somebody else's, and so may the same words with another
 * picture under the same name. A title that version doesn't have stays as in the base.
 * An invited person's save is known by its receipt alone: the owner's text is never theirs.
 */
export function arrivedText({ view }: NoteNow, state: NoteHoldState): (DraftText & { version: number }) | undefined {
  const { base, baseVersion, unanswered, unansweredFirst, member } = state;
  if (member) return undefined;
  for (const p of view.posts) {
    if (p.seq <= baseVersion || p.made_by?.kind !== "owner" || p.author) continue;
    const text = { ...latestOf({ ...view, posts: [p] }).text, title: p.title ?? "" };
    const mine = [unanswered, unansweredFirst].find((t) => t && sameBodyAndFiles(t, text)) ?? triedBetween(state, text);
    if (!mine) continue;
    return {
      version: p.seq,
      title: p.title?.normalize() === mine.title.normalize() ? mine.title : base.title,
      body: mine.body,
      files: mine.files,
    };
  }
  return undefined;
}

/** The version since this hold last knew that has what went out from here: its answer was lost, or the server kept the owner's draft by itself. */
export function keptText(now: NoteNow, state: NoteHoldState): (DraftText & { version: number }) | undefined {
  const saved = state.member && arrivedSave(now.view, state.baseVersion, state.newId);
  if (saved) return { ...saved, version: state.baseVersion + 1 };
  return arrivedText(now, state) ?? arrivedText(now, { ...state, unanswered: state.base });
}

/**
 * This text as one of the saves in between, of which only marks are kept. A mark has the title and the files together, so
 * under a title that is not known its files are not either: then it counts only when it has no file the base doesn't have.
 */
function triedBetween(state: NoteHoldState, text: DraftText): DraftText | undefined {
  const { base, unanswered, unansweredFirst } = state;
  if (!triedBody(state, text.body)) return undefined;
  if (wasTried(state, text)) return text;
  const titles = [base, unanswered, unansweredFirst].flatMap((t) => (t ? [t.title] : []));
  if (titles.some((title) => wasTried(state, { ...text, title }))) return { ...text, title: base.title };
  const known = new Set(base.files.map(fileSaid));
  return text.files.every((f) => known.has(fileSaid(f))) ? { ...base, body: text.body } : undefined;
}

/**
 * The body of the save that began this live draft without an answer: the draft has the id only this editor sent, and
 * just one text went out with it. No version may hold it, so it says which lines are the same, and is no base.
 */
export function begunBody({ draft }: NoteNow, { draftId, newId, unanswered, unansweredFirst }: NoteHoldState): string | undefined {
  return !draftId && draft?.live && draft.id === newId && !unansweredFirst ? unanswered?.body : undefined;
}

/** The text and the files of a version. */
const versionOf = (view: ThreadView, version: number): DraftText =>
  latestOf({ ...view, posts: view.posts.filter((p) => p.seq === version) }).text;

const inBoth = (a: DraftText, b: DraftText) => a.files.filter((f) => b.files.some((x) => fileSaid(x) === fileSaid(f)));

/** A refused save reads and goes out again at once. A change long after the version is somebody who saw these words. */
const AT_ONCE_MS = 60_000;

/**
 * The version that was kept when the other side's save met `mine`, the last text saved here, and that alone has lines or
 * a file of it now: `after` doesn't have them. before: the version mine was saved on. here: the files the editor still has.
 */
function replacedAt(
  { view, version, draft }: NoteNow,
  mine: DraftText,
  before: number,
  after: DraftText,
  here: DraftText,
): number | undefined {
  // Theirs is the draft, or a version by now when something was written here since. Of lines only the draft tells.
  const at = draft?.dirty ? version : version - 1;
  const kept = view.posts.find((p) => p.seq === at);
  if (at <= before || !draft?.live || !kept || draft.updated_at - kept.created_at > AT_ONCE_MS) return undefined;
  const there = versionOf(view, at);
  if (there.body !== mine.body) return undefined;
  const old = versionOf(view, before);
  if (bothChanged(old.files, inBoth(there, { ...mine, files: inBoth(mine, here) }), after.files)) return at;
  const still = new Set([...old.body.split("\n"), ...after.body.split("\n")]);
  return draft.dirty && mine.body.split("\n").some((line) => line.trim() && !still.has(line)) ? at : undefined;
}

/** An edit in the unanswered save counts only while the editor still has it. */
function lostEdit(base: DraftText, arrived: DraftText, mine: DraftText, after: DraftText): boolean {
  const title = arrived.title.normalize();
  if (title && title !== base.title.normalize() && title === mine.title.normalize() && title !== after.title.normalize()) return true;
  if (bothChanged(base.files, inBoth(arrived, mine), after.files)) return true;
  if (arrived.body === base.body || arrived.body === after.body || mine.body === after.body) return false;
  return lostLines(base.body, arrived.body, mine.body, after.body);
}

/** What is said when a version holds my edit but the merged note no longer does. */
export function heldStrip(
  now: NoteNow,
  mine: DraftText,
  after: DraftText,
  base: DraftText,
  savedOn?: number,
  arrived?: DraftText & { version: number },
) {
  const at = savedOn === undefined ? undefined : replacedAt(now, base, savedOn, after, mine);
  if (at) return mergeStrip(undefined, at);
  return arrived && lostEdit(base, arrived, mine, after) ? mergeStrip(undefined, arrived.version) : undefined;
}

/** What is said when lines of mine and of this version met. */
export function stripOf(view: ThreadView, version: number, before: number, base: DraftText, member?: NoteOwner) {
  const who = writersOf(view, member);
  if (version > before + 1) {
    const others = view.posts.filter((p) => p.seq > before && p.seq <= version && othersWrote(p, who)).map((p) => p.seq);
    // All of them your own, from another device.
    if (!others.length) return mergeStrip(undefined, version);
    // Keeping the owner's draft can add a version before the agent writes. It changed no lines from our base.
    const kept = view.posts.find((p) => p.seq === version - 1);
    if (member || version !== before + 2 || !kept || kept.summary !== base.body || kept.title !== base.title) {
      return mergeStrip(undefined, Math.max(...others), "Someone");
    }
  }
  const post = view.posts.find((p) => p.seq === version);
  return mergeStrip(post?.made_by, version, who(post));
}

/** The newest version after `before` that changed one of these files, or took one out of the list or the text. */
export function changedAt(view: ThreadView, before: number, names: string[]): number {
  const at = (version: number) => {
    const { files, body } = versionOf(view, version);
    return names.map((name) => `${files.find((f) => f.name === name)?.sha256} ${filePlaced(name, files, body)}`).join();
  };
  return Math.max(0, ...view.posts.map((p) => p.seq).filter((seq) => seq > before && at(seq) !== at(seq - 1)));
}

/** A save with no answer may already have made a draft under this id. */
export async function findDraft(client: Client, id: string) {
  try {
    return await client.call("draft", { params: { id } });
  } catch (e) {
    if (!isGone(e)) throw e;
    return undefined;
  }
}

/** Where to look for an unanswered or refused save. A new draft may have become a note by now. */
export async function findChange(client: Client, { artifactId, draftId, newId, revision }: NoteHoldState) {
  if (artifactId) return { canvas: artifactId, first: false };
  const d = await findDraft(client, draftId ?? newId);
  if (!d || (draftId && d.revision === revision)) return undefined;
  // Under an id only this editor has, somebody went on from a try of its own: all of theirs stays.
  return d.artifact_id ? { canvas: d.artifact_id, first: !draftId } : { draftOnly: d };
}
