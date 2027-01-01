// Where an editor's text and the server's other text meet: which text both were made from, and the two merged from there.
// state is what the hold knew before it goes on from the server's text.
import { sameText, type DraftText } from "./draftTexts.ts";
import { arrivedSave } from "./memberNote.ts";
import type { Met, NoteHoldState } from "./noteHoldState.ts";
import { mergeNote } from "./noteMerge.ts";
import { arrivedText, begunBody, changedAt, heldStrip, isUnkept, keptText, stripOf, type NoteNow } from "./noteRead.ts";
import { triedFiles, wasTried } from "./noteSave.ts";
import { stripAbout, type Begun } from "./noteTold.ts";
import { backStrip, mergeStrip } from "./noteWords.ts";

/** Mine with the text of a draft without a version: nothing else holds that text. */
export function metDraft(mine: DraftText, theirs: DraftText, state: NoteHoldState): Met {
  const { text, clashes } = mergeNote(wasTried(state, theirs) ? theirs : state.base, mine, theirs, true);
  return { text, same: sameText(text, theirs), strip: clashes ? mergeStrip(undefined, 0) : undefined, unkept: true };
}

/** Mine with the note's text now. Where both changed a line, theirs stays too when no version holds it. */
export function metNote(mine: DraftText, now: NoteNow, state: NoteHoldState, first = false, unkept = first || isUnkept(now)): Met & Begun {
  const { theirs, version, view } = now;
  const receipt = state.member && arrivedSave(view, state.baseVersion, state.newId);
  const arrived = arrivedText(now, state);
  // Only a live draft can match by text alone. A version needs its author or the member's receipt.
  const latest = view.posts.find((p) => p.seq === version);
  const ownLatest = version > state.baseVersion && latest?.made_by?.kind === "owner" && !latest.author;
  const mineNow = !state.member && (isUnkept(now) || ownLatest) && wasTried(state, theirs);
  const base = receipt ?? (mineNow ? theirs : ((first ? undefined : arrived) ?? state.base));
  const { text, clashes, back, met } = mergeNote(
    base,
    mine,
    theirs,
    unkept,
    arrived?.body ?? begunBody(now, state),
    triedFiles(state, theirs),
  );
  const other = unkept ? undefined : stripOf(view, version, state.baseVersion, state.base, state.member);
  // Who wrote elsewhere in the note since didn't touch a file that met.
  const changed = other && met ? changedAt(view, state.baseVersion, met) : 0;
  const said = changed ? stripAbout(view, changed, state.member) : other;
  const held = heldStrip(now, mine, text, state.base, state.savedOn, arrived);
  const strip = held ?? (clashes ? ((back ? backStrip(said) : said) ?? mergeStrip(undefined, 0)) : undefined);
  const same = sameText(text, theirs);
  const kept = keptText(now, state);
  const waits = !same && !sameText(mine, kept ?? state.base);
  return { text, same, strip, other, unkept, kept: !!kept, begunOn: waits ? (kept?.version ?? state.baseVersion) : undefined };
}
