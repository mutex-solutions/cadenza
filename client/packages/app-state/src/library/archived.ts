// What an agent archived: who and when, and telling the server which of it the person has seen.
import type { Client } from "@cadenza/app-transport";
import type { ArchivedBy, ArchivedRow, LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { shortAgo } from "./wording.ts";

/** "Archived by Claude Code · 2h" */
export function archivedLine(by: ArchivedBy, now: number = Date.now()): string {
  return `Archived by ${agentLabel(by.agent)} · ${shortAgo(by.at, now)}`;
}

/** The most artifacts the server takes in one call. */
const MOST = 200;
const WAIT_MS = 500;

/** What each server was told, or is about to be. */
const told = new WeakMap<object, { seen: Set<string>; next: Map<string, ArchivedRow> }>();

/**
 * Says that these rows of Archived were on screen, each with when it was archived: a call that arrives late must not count
 * for a later archiving. The server deletes nothing an agent archived before that, so a call that fails
 * is left for the next time they show.
 */
export function sawArchived(client: Pick<Client, "call">, items: readonly Pick<LibraryItem, "id" | "archived_by">[]): void {
  const state = told.get(client) ?? { seen: new Set<string>(), next: new Map<string, ArchivedRow>() };
  told.set(client, state);
  const waiting = state.next.size > 0;
  for (const { id, archived_by: by } of items) {
    // Archived again later, it has to be seen again.
    const key = `${id}@${by?.at}`;
    if (!by || state.seen.has(key)) continue;
    state.seen.add(key);
    state.next.set(key, { id, at: by.at });
  }
  if (waiting || !state.next.size) return;
  setTimeout(() => {
    const all = [...state.next];
    state.next.clear();
    for (let i = 0; i < all.length; i += MOST) {
      const some = all.slice(i, i + MOST);
      client
        .call("archived-seen", { body: { rows: some.map(([, row]) => row) } })
        .catch(() => some.forEach(([key]) => state.seen.delete(key)));
    }
  }, WAIT_MS);
}
