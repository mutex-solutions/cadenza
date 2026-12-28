// Runs LAN discovery: wires the injected native module and timer to the
// protocol parser and server store.
import { parseAnnounce, type DiscoveredServer } from "./protocol";
import { ServerStore } from "./store";

/** @internal Exported for its tests. How often expired servers are pruned while discovering. */
export const PRUNE_INTERVAL_MS = 1_000;

/** How many changes show at once between two prunes; those after them show together at the next one. */
const REDRAWS_AT_ONCE = 10;

interface DiscoverySubscription {
  remove(): void;
}

/** The slice of the native module discovery needs. */
export interface DiscoveryNative {
  start(): void;
  stop(): void;
  addListener(event: "onAnnounce", listener: (announce: unknown) => void): DiscoverySubscription;
  addListener(event: "onError", listener: (error: unknown) => void): DiscoverySubscription;
}

export interface DiscoveryOptions {
  /** The native module, or null where discovery is unavailable (web, tests). */
  native: DiscoveryNative | null;
  onServers: (servers: DiscoveredServer[]) => void;
  now?: () => number;
  setInterval?: (callback: () => void, ms: number) => unknown;
  clearInterval?: (handle: unknown) => void;
  onError?: (error: unknown) => void;
}

export interface DiscoveryHandle {
  stop(): void;
}

/** Shows the servers: a few changes at once, those after them together at the next prune. */
function redrawer(show: () => void) {
  // Any device on the network can announce, as often as it likes: the screen is not drawn anew for each.
  let redraws = 0;
  let waiting = false;
  const draw = () => {
    redraws++;
    waiting = false;
    show();
  };
  return {
    changed() {
      if (redraws < REDRAWS_AT_ONCE) draw();
      else waiting = true;
    },
    pruned(some: boolean) {
      if (some || waiting) draw();
      redraws = 0;
    },
  };
}

/** Starts discovery and reports the servers heard; each valid announce refreshes that server's 30-second lifetime. */
export function discover(options: DiscoveryOptions): DiscoveryHandle {
  const { native } = options;
  if (!native) {
    options.onServers([]);
    return { stop: () => undefined };
  }
  const now = options.now ?? Date.now;
  const schedule = options.setInterval ?? ((callback: () => void, ms: number) => globalThis.setInterval(callback, ms));
  const cancel = options.clearInterval ?? ((handle: unknown) => globalThis.clearInterval(handle as ReturnType<typeof setInterval>));
  const report = (error: unknown) => options.onError?.(error);
  const store = new ServerStore();
  let stopped = false;
  let removeListeners: (() => void)[] = [];
  let timer: unknown;
  let hasTimer = false;
  let started = false;

  const screen = redrawer(() => options.onServers(store.list()));
  const clearListeners = () => {
    for (const remove of removeListeners) remove();
    removeListeners = [];
  };

  try {
    const announceSubscription = native.addListener("onAnnounce", (raw) => {
      if (stopped) return;
      const server = parseAnnounce(raw);
      if (!server) return;
      if (!store.record(server, now())) return;
      screen.changed();
    });
    removeListeners.push(() => announceSubscription.remove());
    const errorSubscription = native.addListener("onError", (error) => {
      if (stopped) return;
      report(error);
    });
    removeListeners.push(() => errorSubscription.remove());
    native.start();
    started = true;
    timer = schedule(() => {
      if (stopped) return;
      screen.pruned(store.prune(now()));
    }, PRUNE_INTERVAL_MS);
    hasTimer = true;
  } catch (error) {
    report(error);
    clearListeners();
    if (started) {
      try {
        native.stop();
      } catch (stopError) {
        report(stopError);
      }
    }
    return { stop: () => undefined };
  }

  return {
    stop() {
      if (stopped) return;
      stopped = true;
      if (hasTimer) {
        cancel(timer);
        hasTimer = false;
      }
      clearListeners();
      try {
        native.stop();
      } catch (error) {
        report(error);
      }
      store.clear();
    },
  };
}
