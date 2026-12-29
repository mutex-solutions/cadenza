// Where an editor's text and the server's other text meet: which text both were made from, and the two merged from there.
// state is what the hold knew before it goes on from the server's text.
import { sameText, type DraftText } from "./draftTexts.ts";
import { arrivedSave } from "./memberNote.ts";
import type { Met, NoteHoldState } from "./noteHoldState.ts";
import { mergeNote } from "./noteMerge.ts";
import { arrivedText, begunBody, heldStrip, isUnkept, stripOf, type NoteNow } from "./noteRead.ts";
import { mergeStrip } from "./noteWords.ts";

/** Whether a text of the server is an earlier save of this editor that got no answer. */
export function isOwn(theirs: DraftText, { unanswered, unansweredFirst }: NoteHoldState): boolean {
  return [unanswered, unansweredFirst].some((t) => t && sameText(t, theirs));
}

/** Mine with the text of a draft without a version: nothing else holds that text. */
export function metDraft(mine: DraftText, theirs: DraftText, state: NoteHoldState): Met {
  const { text, clashes } = mergeNote(isOwn(theirs, state) ? theirs : state.base, mine, theirs, true);
  return { text, same: sameText(text, theirs), strip: clashes ? mergeStrip(undefined, 0) : undefined, unkept: true };
}

/** Mine with the note's text now. Where both changed a line, theirs stays too when no version holds it. */
export function metNote(
  mine: DraftText,
  now: NoteNow,
  state: NoteHoldState,
  savedOn: number | undefined,
  first = false,
  unkept = first || isUnkept(now),
): Met {
  const { theirs, version, view } = now;
  const receipt = state.member && arrivedSave(view, state.baseVersion, state.newId);
  const arrived = arrivedText(now, state);
  const base = receipt ?? (isOwn(theirs, state) ? theirs : ((first ? undefined : arrived) ?? state.base));
  const { text, clashes } = mergeNote(base, mine, theirs, unkept, arrived?.body ?? begunBody(now, state));
  const other = unkept ? undefined : stripOf(view, version, state.baseVersion, state.base, state.member);
  const held = heldStrip(now, mine, text, state.base, savedOn, arrived);
  const strip = held ?? (clashes ? (other ?? mergeStrip(undefined, 0)) : undefined);
  return { text, same: sameText(text, theirs), strip, other, unkept };
}
