// Recently viewed in this browser: kept in localStorage, where public pages on this server add what they show.
import { RECENT_KEY, RecentStore } from "@cadenza/app-state";

/** The store, loaded now and again whenever another tab or a public page saves the list. */
export function browserRecent(storage: () => Storage = () => localStorage): RecentStore {
  const store = new RecentStore({
    shelf: {
      read: () => storage().getItem(RECENT_KEY),
      write: (raw) => storage().setItem(RECENT_KEY, raw),
    },
  });
  void store.load();
  window.addEventListener("storage", (e) => {
    if (e.key === RECENT_KEY || e.key === null) void store.load();
  });
  return store;
}
