// The library reads its own rows. Load the live connection alongside them, once signed in, or on a direct thread read.
import { deleteSavedCopy, emptySyncState, type SyncEngine, type SyncState } from "@cadenza/app-transport";
import { untilLoaded } from "./staleChunks.ts";

export type HomeSync = Omit<SyncEngine, "firstReads" | "refreshInbox">;

export function homeSync(
  onChange: SyncEngine["onChange"],
  options: ConstructorParameters<typeof SyncEngine>[0],
): HomeSync & { followFrom(after: number): void } {
  let live: SyncEngine | undefined;
  let loading: Promise<SyncEngine> | undefined;
  let session = 0;
  let running = false;
  let resting = false;
  let cursor = 0;
  const listeners = new Set<(state: SyncState) => void>();

  function load() {
    return (loading ??= untilLoaded(() => import("./live.ts")).then(({ connect }) => {
      live = connect(options);
      live.subscribe((state) => {
        for (const f of listeners) f(state);
      });
      if (resting) live.rest();
      return live;
    }));
  }

  // A read waiting for the file must never run under the next sign-in.
  async function read<T>(run: (engine: SyncEngine) => Promise<T>): Promise<T> {
    const before = session;
    const engine = live ?? (await load());
    if (before !== session) throw new DOMException("Signed out", "AbortError");
    return run(engine);
  }

  function stop() {
    running = false;
    cursor = 0;
    live?.stop();
  }

  return {
    onChange,
    getState: () => live?.getState() ?? emptySyncState,
    subscribe(f) {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    followFrom(after) {
      if (!running && Number.isSafeInteger(after) && after > 0) cursor = after;
    },
    async start() {
      if (running) return;
      running = true;
      const before = session;
      const engine = live ?? (await load().catch(() => undefined));
      if (!engine) {
        loading = undefined;
        running = false;
        return;
      }
      if (!running || before !== session) return;
      engine.firstReads.followFrom(cursor);
      cursor = 0;
      return engine.start();
    },
    stop,
    async clear() {
      session++;
      running = false;
      cursor = 0;
      if (live) return live.clear();
      // Signing out must work even when the file can't be fetched.
      await Promise.all([deleteSavedCopy(options.storage), options.onClear?.()]);
    },
    rest() {
      resting = true;
      live?.rest();
    },
    wake() {
      resting = false;
      live?.wake();
    },
    reconnect: () => live?.reconnect(),
    scheduleThread: (id) => live?.scheduleThread(id),
    openThread: (id) => read((engine) => engine.openThread(id)),
    refreshThread: (id) => read((engine) => engine.refreshThread(id)),
    markRead: (id) => read((engine) => engine.markRead(id)),
  };
}
