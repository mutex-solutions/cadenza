// Brings back the answers and comments that were written and not sent, and the canvas text that was not saved, before
// the app closed.
import { useEffect, useState } from "react";
import type { Source } from "@cadenza/app-state";
import { loadUnsavedCanvases } from "../features/canvas/unsavedCanvases";
import type { SecureStoreLike } from "../lib/session";
import { unsent } from "../lib/unsent";

/** Loads the unsent words of each source once. False until those of the first sources are there, so no card opens without them. */
export function useKeptWords(store: SecureStoreLike, sources: readonly Source[] | undefined): boolean {
  const [ready, setReady] = useState(false);
  const [asked] = useState(() => new Set<string>());
  useEffect(() => {
    if (!sources) return;
    const fresh = sources.map((s) => s.id).filter((id) => !asked.has(id));
    fresh.forEach((id) => asked.add(id));
    void Promise.all(fresh.flatMap((id) => [unsent.load(store, id), loadUnsavedCanvases(store, id)])).then(() => setReady(true));
  }, [store, sources, asked]);
  return ready;
}
