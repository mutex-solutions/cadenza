import type { SyncEngine } from "@cadenza/app-transport";

/**
 * Reads an open artifact again when a CLI changes while a correction waits on it: removing the CLI or revoking the session
 * ends what the card waits for, and that change names no artifact. Not otherwise, as the phone draws what it reads anew,
 * which restarts a web page or video. Returns how to stop.
 */
export function followSessions(sync: Pick<SyncEngine, "getState" | "onChange" | "scheduleThread">, id: string): () => void {
  return sync.onChange((e) => {
    const waits = sync.getState().threads[id]?.replies.some((r) => r.correction && !r.delivered);
    if (waits && e?.kind === "machine.changed") sync.scheduleThread(id);
  });
}
