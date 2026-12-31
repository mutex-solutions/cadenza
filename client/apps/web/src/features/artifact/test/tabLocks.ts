// Tab locks (navigator.locks) for tests: the DOM of the tests has none, like a browser on a plain http address.

/** Locks as a browser has them, for one name at a time. */
function tabLocks() {
  const held = new Map<string, { free: () => void; lose: (e: Error) => void }>();
  return {
    async request(name: string, o: { steal?: boolean }, f: (lock: object | null) => unknown) {
      await Promise.resolve();
      const now = held.get(name);
      if (now && !o.steal) return f(null);
      now?.lose(new DOMException("stolen", "AbortError"));
      return new Promise((free, lose) => {
        const mine = { free: () => free(undefined), lose };
        held.set(name, mine);
        void Promise.resolve(f({ name })).then(() => {
          if (held.get(name) === mine) held.delete(name);
          mine.free();
        });
      });
    },
  };
}

/** Runs as in a browser with tab locks. */
export async function withTabLocks(run: () => Promise<void>): Promise<void> {
  Object.defineProperty(navigator, "locks", { configurable: true, value: tabLocks() });
  try {
    await run();
  } finally {
    Reflect.deleteProperty(navigator, "locks");
  }
}
