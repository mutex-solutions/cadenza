// Bringing the other side's lines into an editor somebody types in, on the web and the phone.
import { sameText, type DraftText } from "./draftTexts.ts";
import type { Ahead } from "./noteHoldState.ts";
import { mergeNote } from "./noteMerge.ts";
import type { NoteStrip } from "./noteWords.ts";

/** An editor as showing needs it. */
export interface NoteEditorText {
  text(): DraftText;
  /** Puts `next`, made from `from`, into the editor; false when the editor has another text by now or can't take it. */
  apply(next: DraftText, from: DraftText): Promise<boolean>;
}

/** The editor's text now with what it doesn't show yet, and what to say about lines both sides changed. */
export function withAhead(now: DraftText, ahead: Ahead): { text: DraftText; strip?: NoteStrip } {
  const { text, clashes } = mergeNote(ahead.from, now, ahead.text, ahead.unkept);
  return { text, strip: ahead.strip ?? (clashes && !ahead.unkept ? ahead.other : undefined) };
}

/**
 * Brings `ahead` into the editor; what was typed meanwhile stays, and is merged in first. shown is false when the
 * editor didn't take it though nothing was typed: it is asked again later, for at once would never end.
 */
export async function showAhead(editor: NoteEditorText, ahead: Ahead): Promise<{ shown: boolean; strip?: NoteStrip }> {
  for (;;) {
    const now = editor.text();
    const { text, strip } = withAhead(now, ahead);
    if (await editor.apply(text, now)) return { shown: true, strip };
    if (sameText(editor.text(), now)) return { shown: false, strip };
  }
}
