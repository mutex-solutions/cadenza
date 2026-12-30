import { useEffect, useSyncExternalStore } from "react";
import { useFront } from "./useFront";

interface Watched<State> {
  subscribe(tell: () => void): () => void;
  getState(): State;
  start(): () => void;
  leave(): void;
  back(): void;
}

/** What a list holds now. It is read again and again while it is on the screen and the app in front. */
export function useWatched<State>(list: Watched<State>): State {
  useEffect(() => list.start(), [list]);
  useFront({ gone: () => list.leave(), back: () => list.back() });
  return useSyncExternalStore(list.subscribe, list.getState);
}
