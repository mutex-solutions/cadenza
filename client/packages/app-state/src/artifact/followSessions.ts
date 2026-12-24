import type { SyncEngine } from "@cadenza/app-transport";

/**
 * Reads an open artifact again when a CLI changes: removing one ends its sessions, which the cards say, and that change
 * names no artifact. Returns how to stop.
 */
export function followSessions(sync: Pick<SyncEngine, "onChange" | "refreshThread">, id: string): () => void {
  return sync.onChange((e) => {
    if (e?.kind === "machine.changed") void sync.refreshThread(id).catch(() => undefined);
  });
}
