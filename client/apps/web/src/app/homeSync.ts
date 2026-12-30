// The library reads its own rows. Load the live connection alongside them, once signed in, or on a direct thread read.
import { deleteSavedCopy, emptySyncState, type SyncEngine, type SyncState } from "@cadenza/app-transport";
import type { Hearers } from "./heard.ts";
import { untilLoaded } from "./staleChunks.ts";

export type HomeSync = Omit<SyncEngine, "firstReads" | "refreshInbox">;

/** Who hears how the connection is. They may start to listen before its file is here. */
function stateListeners() {
  const listeners = new Set<(state: SyncState) => void>();
  return {
    tell(state: SyncState) {
      for (const f of listeners) f(state);
    },
    subscribe(f: (state: SyncState) => void) {
      listeners.add(f);
      return () => listeners.delete(f);
    },
  };
}

/** What a thread's screen asks of the connection, once that is here. */
function threadReads(read: <T>(run: (engine: SyncEngine) => Promise<T>) => Promise<T>) {
  return {
    openThread: (id: string, retry?: AbortSignal) => read((engine) => engine.openThread(id, retry)),
    refreshThread: (id: string) => read((engine) => engine.refreshThread(id)),
    markRead: (id: string) => read((engine) => engine.markRead(id)),
  };
}

type Options = ConstructorParameters<typeof SyncEngine>[0];
type HomeConnection = HomeSync & { followFrom(after: number): void };

export function homeSync(onChange: SyncEngine["onChange"], options: Options, hearers: () => Hearers): HomeConnection {
  let live: SyncEngine | undefined;
  let loading: Promise<SyncEngine> | undefined;
  let session = 0;
  let running = false;
  let resting = false;
  let cursor = 0;
  const { tell, subscribe } = stateListeners();

  function load() {
    return (loading ??= untilLoaded(() => import("./live.ts")).then(({ connect, heard }) => {
      live = connect({ ...options, ...heard(options.client, hearers()) });
      live.subscribe(tell);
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
    subscribe,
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
    answered: () => live?.answered(),
    scheduleThread: (id) => live?.scheduleThread(id),
    ...threadReads(read),
  };
}
