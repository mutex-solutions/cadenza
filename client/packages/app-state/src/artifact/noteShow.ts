// Bringing the other side's lines into an editor somebody types in, on the web and the phone.
import { sameText, type DraftText } from "./draftTexts.ts";
import type { Ahead, Full } from "./noteHoldState.ts";
import { mergeNote } from "./noteMerge.ts";
import { backStrip, type NoteStrip } from "./noteWords.ts";

/** An editor as showing needs it. */
export interface NoteEditorText {
  text(): DraftText;
  /** Puts `next`, made from `from`, into the editor; false when the editor has another text by now or can't take it. */
  apply(next: DraftText, from: DraftText): Promise<boolean>;
}

/** The editor's text now with what it doesn't show yet, and what to say about lines both sides changed. */
function withAhead(now: DraftText, ahead: Ahead): { text: DraftText; strip?: NoteStrip } {
  const { text, clashes, back } = mergeNote(ahead.from, now, ahead.text, ahead.unkept);
  return { text, strip: ahead.strip ?? (clashes && !ahead.unkept ? (back ? backStrip(ahead.other) : ahead.other) : undefined) };
}

/** What is owed to an editor that shows `from`; nothing when it has it all. */
export function aheadOf(from: DraftText, { text, strip, other, unkept }: Full): Ahead | undefined {
  if (sameText(from, text)) return undefined;
  return { from, text, ...(strip && { strip }), ...(other && { other }), ...(unkept && { unkept }) };
}

/** mine with what the editor doesn't show yet, if anything. */
export function withOwed(mine: DraftText, ahead?: Ahead): Full {
  return ahead ? { ...withAhead(mine, ahead), other: ahead.other, unkept: ahead.unkept } : { text: mine };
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
