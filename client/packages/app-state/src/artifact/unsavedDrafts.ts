// Canvas text that could not be saved when its editor closed, kept in memory so that opening the editor again shows it.
// It belongs to the person who typed it in the source it was typed for, and nobody else gets it.
import type { DraftHold, DraftText } from "./drafts.ts";

interface UnsavedDraft {
  content: DraftText;
  error: unknown;
  /** The editor's hold on its draft: what it last saw of it, so a retry can't replace a newer save unseen. */
  hold: DraftHold;
}

/** One person at one source; someone else there is another object. */
type DraftOwner = object;

/** What an editor opens. The canvas comes first: its draft may be another one when the editor opens again. */
export function draftKey(draftId: string | undefined, artifactId: string | undefined): string {
  return artifactId ? `a:${artifactId}` : draftId ? `d:${draftId}` : "new";
}

export class UnsavedDrafts {
  private readonly owners = new Map<unknown, DraftOwner>();
  private kept: { owner: DraftOwner; key: string; draft: UnsavedDraft }[] = [];

  get size(): number {
    return this.kept.length;
  }

  /** Who is typing in a source now; an editor asks once, when it opens. */
  owner(source: unknown): DraftOwner {
    const owner = this.owners.get(source) ?? {};
    this.owners.set(source, owner);
    return owner;
  }

  /** False once someone else took the owner's place. */
  isHere(owner: DraftOwner): boolean {
    return [...this.owners.values()].includes(owner);
  }

  /** Keeps a draft for its owner; false when someone else is there now. */
  keep(owner: DraftOwner, key: string, draft: UnsavedDraft): boolean {
    if (!this.isHere(owner)) return false;
    this.kept.push({ owner, key, draft });
    return true;
  }

  /** Takes the newest kept draft out, to show it again; an older one of the same canvas comes next time. */
  take(owner: DraftOwner, key: string): UnsavedDraft | undefined {
    const found = this.kept.filter((k) => k.owner === owner && k.key === key).at(-1);
    this.kept = this.kept.filter((k) => k !== found);
    return found?.draft;
  }

  /** The person left the source, or without one, every source. */
  forget(source?: unknown): void {
    if (source === undefined) this.owners.clear();
    else this.owners.delete(source);
    this.kept = this.kept.filter((k) => this.isHere(k.owner));
  }
}
