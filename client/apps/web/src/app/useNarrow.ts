import { useSyncExternalStore } from "react";

const QUERY = "(max-width: 40rem)";

function subscribe(f: () => void): () => void {
  if (typeof matchMedia !== "function") return () => {};
  const mq = matchMedia(QUERY);
  mq.addEventListener("change", f);
  return () => mq.removeEventListener("change", f);
}

/** A phone-width window (the mock's phone layout, below 40rem). */
export function useNarrow(): boolean {
  return useSyncExternalStore(subscribe, () => typeof matchMedia === "function" && matchMedia(QUERY).matches);
}
