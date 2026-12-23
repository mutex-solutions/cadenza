// Canvas edits that failed to save when the editor closed, kept in this page so reopening the editor can retry them;
// until then the browser asks before the page goes. They belong to the person who typed them: an editor still saving
// when someone else signs in keeps nothing.
import type { DraftHold, DraftText } from "@cadenza/app-state";

interface UnsavedDraft {
  content: DraftText;
  error: unknown;
  /** The editor's hold on its draft: what it last saw of it, so a retry can't replace a newer save unseen. */
  hold: DraftHold;
}

const drafts = new Map<string, UnsavedDraft>();
let person = 0;

/** Asks before the page is left: for a `beforeunload` listener. */
export function askBeforeLeaving(e: BeforeUnloadEvent): void {
  e.preventDefault();
  e.returnValue = "";
}

function watch(): void {
  if (drafts.size) window.addEventListener("beforeunload", askBeforeLeaving);
  else window.removeEventListener("beforeunload", askBeforeLeaving);
}

/** Who is typing now; an editor asks once, when it opens. */
export function draftOwner(): number {
  return person;
}

/** Keeps a draft for its owner; false when someone else is here now. */
export function keepUnsaved(owner: number, key: string, draft: UnsavedDraft): boolean {
  if (owner !== person) return false;
  drafts.set(key, draft);
  watch();
  return true;
}

/** Takes a kept draft out, to show it again. */
export function takeUnsaved(key: string): UnsavedDraft | undefined {
  const d = drafts.get(key);
  drafts.delete(key);
  watch();
  return d;
}

export function forgetUnsavedDrafts(): void {
  person += 1;
  drafts.clear();
  watch();
}
