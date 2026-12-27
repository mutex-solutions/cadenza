// Moving a note from this phone to a source. The source gets it under an id the phone made and wrote down first, so
// a second try after a lost answer can't make two notes. The phone's file goes only after the source confirmed
// the same text. Earlier texts kept on the phone do not move.
import { PlainError } from "@cadenza/app-transport";
import type { DraftText, NoteHold } from "@cadenza/app-state";
import { sameNote } from "./sameNote";
import type { NoteLink } from "./sessionState";
import type { NoteRecord, NoteStore } from "./store";

/** What the phone says before a note moves: who will read it on the source, by the person's access level. */
export function moveWords(sourceName: string, level: number | undefined): string {
  if (level === undefined) return `On ${sourceName}, your agents may see its title or read it, as your access level says.`;
  return level >= 4 ? `On ${sourceName}, your agents can read it.` : `On ${sourceName}, your agents will see its title.`;
}

/** Where a note goes, and who can read it there. */
export interface MoveTo {
  place: string;
  onlyYou: boolean;
}

/** A move that began, as the note's file keeps it. left: where earlier tries may have left a version. */
type Moving = MoveTo & { state: unknown; left?: string[] };

/** The hold on the note at its source. @internal Exported for its tests. */
export interface MoveLink extends Pick<NoteLink, "artifactId" | "save" | "keep" | "snapshot"> {
  /** Deletes the note there while it holds only what this phone sent, and says what is left. */
  takeBack: NoteHold["takeBack"];
  /** The state to write down before `text` is sent: a later try then knows it as this phone's own. */
  sending(text: DraftText): unknown;
}

export interface MoveDeps {
  from: NoteStore;
  /** The notes this phone has of a source. */
  at: (place: string) => NoteStore;
  /** The note on a source: a new hold, or the one an earlier try wrote down. Undefined for a source no longer on this phone. */
  link: (to: MoveTo, state?: unknown) => MoveLink | undefined;
  nameOf: (place: string) => string;
  /** Writes what is typed and not in the file yet. */
  settle: () => Promise<void>;
}

/**
 * Moves the note to the source. It rejects when the source did not take it, or when the note changed meanwhile: the note
 * is then still on the phone, and the same call tries again. A try with another source or another choice of readers
 * first takes back what the earlier one may have left on its source. Where nobody can say that it's gone, the note
 * goes all the same, and this gives what to tell the person.
 */
export async function moveToSource(key: string, to: MoveTo, d: MoveDeps): Promise<string | undefined> {
  const target = d.at(to.place);
  const still = target.samePerson();
  await d.settle();
  if (!still()) throw new PlainError(SIGNED_OUT);
  const record = await d.from.get(key);
  if (!record) throw new PlainError("There is nothing to move yet.");
  // An earlier try may have left a copy there, and somebody wrote in it since: that is not written over.
  const copy = await target.get(key);
  const changedThere = `This note is already on ${d.nameOf(to.place)}, and was changed there. Open it there until it says Saved, then move this one again.`;
  if (copy?.unsent) throw new PlainError(changedThere);
  let earlier = record.moving as Moving | undefined;
  let left = earlier?.left ?? [];
  if (earlier && (earlier.place !== to.place || earlier.onlyYou !== to.onlyYou)) {
    if (!(await takeBack(record, earlier, to.place, d))) left = [...new Set([...left, earlier.place])];
    earlier = undefined;
  }
  const link = d.link(to, earlier?.state);
  if (!link) throw new PlainError("This source is no longer on this phone.");
  // Written down before anything is sent: the id the source will know the note by, and the texts that may be there.
  const { text } = record;
  if (!(await d.from.replace(record, { ...record, moving: { ...to, state: link.sending(text), left } satisfies Moving })))
    throw new PlainError(CHANGED);
  const out = await link.save(text);
  if (!sameNote(out.text, text)) throw new PlainError(otherWords(d.nameOf(to.place)));
  await unchanged(key, text, d);
  await link.keep();
  const { versions: _versions, moving: _moving, ...rest } = await unchanged(key, text, d);
  // Whoever is signed in there now is not given this person's note.
  if (!still()) throw new PlainError(SIGNED_OUT);
  const state = link.snapshot();
  const there = { ...rest, unsent: false, state, artifactId: link.artifactId, draftId: state.draftId };
  if (!copy) await target.put(there);
  else if (!(await target.replace(copy, there))) throw new PlainError(changedThere);
  // Written in while the other file was: the note goes only as it was sent.
  if (!(await d.from.removeKept(await unchanged(key, text, d)))) throw new PlainError(CHANGED);
  if (!left.length) return undefined;
  return `The note was sent. An earlier version may still be on ${left.map(d.nameOf).join(" and ")}; look there.`;
}

const SIGNED_OUT = "You signed out of this source while the note moved. It stays on this phone.";
const CHANGED = "The note changed while it moved. Move it again to send the new text.";

/** The save brought this note's words in beside the others. */
const otherWords = (name: string) =>
  `The note on ${name} had different text, so it now has both. This copy stays on your phone until you delete it.`;

/** The note's file now; it throws when somebody wrote in the note since `text` was sent. */
async function unchanged(key: string, text: DraftText, d: MoveDeps): Promise<NoteRecord> {
  await d.settle();
  const now = await d.from.get(key);
  if (!now || !sameNote(now.text, text)) throw new PlainError(CHANGED);
  return now;
}

/** Takes back what an earlier try sent. False when nobody can say that nothing is left there. */
async function takeBack(record: NoteRecord, earlier: Moving, place: string, d: MoveDeps): Promise<boolean> {
  const link = d.link(earlier, earlier.state);
  const left = (await link?.takeBack()) ?? "unknown";
  if (left !== "something") {
    // This phone's file of it goes too, unless a word in it is still to be sent. At the same source it is written over.
    const file = earlier.place === place ? undefined : await d.at(earlier.place).get(record.key);
    if (file && !file.unsent) await d.at(earlier.place).removeKept(file);
    return left === "nothing";
  }
  // Moved as chosen then, it goes on in the note that is there, whose text it has not seen: that is still to be merged.
  const artifactId = link?.artifactId;
  if (artifactId) await d.from.replace(record, { ...record, moving: { ...earlier, state: { ...(earlier.state as object), artifactId } } });
  const name = d.nameOf(earlier.place);
  throw new PlainError(
    `An earlier attempt already moved this note to ${name}. It's still there, with the access you chose then. Delete it there first, or move it with the same choice.`,
  );
}
