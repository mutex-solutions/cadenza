/** Follows a list about keys while its page is open and in front. */
import { useEffect, useState, useSyncExternalStore } from "react";

interface Watched<State> {
  subscribe(tell: () => void): () => void;
  getState(): State;
  leave(): void;
  back(): void;
}

export function useWatched<State, Store extends Watched<State>>(make: () => Store & Watched<State>): [Store, State] {
  const [store] = useState(make);
  const state = useSyncExternalStore(store.subscribe, () => store.getState());
  useEffect(() => {
    // A browser gets no push about keys: what came while the page was away shows when the person is back.
    const seen = () => (document.hidden ? store.leave() : store.back());
    seen();
    document.addEventListener("visibilitychange", seen);
    return () => {
      document.removeEventListener("visibilitychange", seen);
      store.leave();
    };
  }, [store]);
  return [store, state];
}
