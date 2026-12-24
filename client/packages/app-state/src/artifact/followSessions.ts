import type { SyncEngine } from "@cadenza/app-transport";

/**
 * Reads an open artifact again when a CLI changes: removing it or revoking a session ends what the cards wait for, and
 * that change names no artifact. Returns how to stop.
 */
export function followSessions(sync: Pick<SyncEngine, "onChange" | "refreshThread">, id: string): () => void {
  return sync.onChange((e) => {
    if (e?.kind === "machine.changed") void sync.refreshThread(id).catch(() => undefined);
  });
}
