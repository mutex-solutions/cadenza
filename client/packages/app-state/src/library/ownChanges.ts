// What you starred or opened here while a server's answer was on its way: that answer doesn't know it yet.
import type { LibraryItem } from "@cadenza/app-transport/api";
import { patchRow, readRow, type LibraryView } from "./view.ts";

/** The changes of every source, kept until an answer asked for after them has come. */
export class OwnChanges {
  /** By source: requests on their way. */
  private readonly waiting = new Map<string, number>();
  /** By "<source>/<artifact>". */
  private readonly edits = new Map<string, Partial<LibraryItem>>();
  /** By "<source>/<artifact>": read up to this change. */
  private readonly reads = new Map<string, number>();
  /** Stars the server hasn't confirmed yet. */
  private readonly open = new Set<string>();

  private edit(key: string, patch: Partial<LibraryItem>): void {
    this.edits.set(key, { ...this.edits.get(key), ...patch });
  }

  /** The source was asked for its library. */
  asked(source: string): void {
    this.waiting.set(source, (this.waiting.get(source) ?? 0) + 1);
  }

  /** Whether an answer of the source is on its way. */
  awaits(source: string): boolean {
    return !!this.waiting.get(source);
  }

  /** It answered, or failed to. With no other request on its way, the next answer knows what is confirmed. */
  answered(source: string): void {
    const left = (this.waiting.get(source) ?? 1) - 1;
    this.waiting.set(source, left);
    if (left) return;
    for (const key of this.reads.keys()) if (key.startsWith(`${source}/`)) this.reads.delete(key);
    for (const key of this.edits.keys()) if (key.startsWith(`${source}/`) && !this.open.has(key)) this.edits.delete(key);
  }

  read(source: string, id: string, until: number): void {
    const key = `${source}/${id}`;
    if (this.waiting.get(source)) this.reads.set(key, Math.max(until, this.reads.get(key) ?? 0));
  }

  /** You starred or unstarred it, and the server is being told. */
  starring(source: string, id: string, on: boolean): void {
    this.edit(`${source}/${id}`, { starred: on });
    this.open.add(`${source}/${id}`);
  }

  refused(source: string, id: string): void {
    this.edits.delete(`${source}/${id}`);
  }

  /** The server knows the star, or refused it. */
  starred(source: string, id: string): void {
    this.open.delete(`${source}/${id}`);
    if (!this.waiting.get(source)) this.edits.delete(`${source}/${id}`);
  }

  /** The view of an answer, with these changes on it. */
  on(source: string, view: LibraryView): LibraryView {
    let v = view;
    for (const [key, edit] of this.edits) if (key.startsWith(`${source}/`)) v = patchRow(v, key.slice(source.length + 1), edit);
    for (const [key, until] of this.reads) if (key.startsWith(`${source}/`)) v = readRow(v, key.slice(source.length + 1), until);
    return v;
  }
}
