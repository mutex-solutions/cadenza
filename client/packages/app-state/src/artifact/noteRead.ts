// Reading the text a note has now, for the hold: its draft when that holds more than the latest version, else that.
import { PlainError, type Client } from "@cadenza/app-transport";
import type { NoteDraft, ThreadView } from "@cadenza/app-transport/api";
import { isGone, latestOf, type DraftText } from "./draftTexts.ts";
import { NoteClosed, type NoteOwner } from "./memberNote.ts";
import { writersOf } from "./authors.ts";
import { mergeStrip } from "./noteWords.ts";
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

/** Whether the live draft's text is in no version yet: then nothing but the draft holds it. */
export const isUnkept = ({ draft }: NoteNow): boolean => !!draft?.live && !!draft.dirty;

/**
 * The body of a save that got no answer, when a version the owner made after this one has just that: so it arrived. The
 * same line in any other text may be somebody else's. An invited person's save is known by its receipt alone: the
 * owner's text is never theirs.
 */
export function arrivedBody({ view }: NoteNow, { baseVersion, unanswered, unansweredFirst, member }: NoteHoldState): string | undefined {
  if (member) return undefined;
  const tries = [unanswered?.body, unansweredFirst?.body];
  return view.posts.find((p) => p.seq > baseVersion && p.made_by?.kind === "owner" && !p.author && tries.includes(p.summary))?.summary;
}

/** The text of a version. */
const bodyOf = (view: ThreadView, version: number): string => view.posts.find((p) => p.seq === version)?.summary ?? "";

/** A refused save reads and goes out again at once. A change long after the version is somebody who saw these words. */
const AT_ONCE_MS = 60_000;

/**
 * Whether lines of `mine`, the last text saved here, are now only in the version that was kept when the other side's
 * save met it: `after` doesn't have them. before: the version mine was saved on.
 */
export function wereReplaced(now: NoteNow, mine: DraftText, before: number, after: DraftText): boolean {
  const { view, version, draft } = now;
  if (version <= before || !draft || !isUnkept(now) || bodyOf(view, version) !== mine.body) return false;
  const kept = view.posts.find((p) => p.seq === version)?.created_at ?? 0;
  if (draft.updated_at - kept > AT_ONCE_MS) return false;
  const still = new Set([...bodyOf(view, before).split("\n"), ...after.body.split("\n")]);
  return mine.body.split("\n").some((line) => line.trim() && !still.has(line));
}

/** What is said when lines of mine and of this version met. */
export function stripOf(view: ThreadView, version: number, before: number, base: DraftText, member?: NoteOwner) {
  if (version > before + 1) {
    // Keeping the owner's draft can add a version before the agent writes. It changed no lines from our base.
    const kept = view.posts.find((p) => p.seq === version - 1);
    if (member || version !== before + 2 || !kept || kept.summary !== base.body || kept.title !== base.title) {
      return mergeStrip(undefined, version, "Someone");
    }
  }
  const post = view.posts.find((p) => p.seq === version);
  return mergeStrip(post?.made_by, version, writersOf(view, member)(post));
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
