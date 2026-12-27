// What the file of an open note holds: its text, and where the note stands with its source.
import type { DraftText } from "@cadenza/app-state";
import { sameNote } from "./sameNote";
import type { SessionDeps } from "./sessionState";
import type { NoteRecord } from "./store";

/** The file for `text`: what is kept, when that says the same. */
export function fileFrom(
  kept: NoteRecord | undefined,
  text: DraftText,
  d: Pick<SessionDeps, "key" | "link" | "now">,
  { unsent, closed }: { unsent: boolean; closed: NoteRecord["closed"] },
): NoteRecord {
  const link = d.link;
  const state = link?.snapshot(unsent ? text : undefined);
  const sameText = !!kept && sameNote(kept.text, text);
  const sameState = () =>
    kept?.unsent === unsent &&
    kept.closed === closed &&
    kept.artifactId === link?.artifactId &&
    JSON.stringify(kept.state) === JSON.stringify(state);
  if (kept && sameText && (!link || sameState())) return kept;
  return {
    ...kept,
    key: d.key,
    text,
    updatedAt: sameText ? kept.updatedAt : d.now(),
    ...(link && { unsent, state, closed, artifactId: link.artifactId, draftId: state?.draftId }),
  };
}
