// Canvas edits that failed to save when the editor closed, kept in this page so reopening the editor can retry them.
// They belong to the person who typed them: an editor still saving when someone else signs in keeps nothing.
import type { DraftPlace } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";

/** What the editor holds: the same fields a draft has. */
export interface DraftContent {
  title: string;
  body: string;
  files: FileRef[];
}

interface UnsavedDraft {
  /** Where it was being saved: the draft may be another one when the editor reopens. */
  place: DraftPlace;
  content: DraftContent;
  error: unknown;
}

const drafts = new Map<string, UnsavedDraft>();
let person = 0;

/** Who is typing now; an editor asks once, when it opens. */
export function draftOwner(): number {
  return person;
}

/** Keeps a draft for its owner; false when someone else is here now. */
export function keepUnsaved(owner: number, key: string, draft: UnsavedDraft): boolean {
  if (owner !== person) return false;
  drafts.set(key, draft);
  return true;
}

/** Takes a kept draft out, to show it again. */
export function takeUnsaved(key: string): UnsavedDraft | undefined {
  const d = drafts.get(key);
  drafts.delete(key);
  return d;
}

export function forgetUnsavedDrafts(): void {
  person += 1;
  drafts.clear();
}
