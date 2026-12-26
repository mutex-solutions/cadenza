// Brings back the answers and comments that were written and not sent, and the canvas text that was not saved, before
// the app closed.
import { useEffect, useState } from "react";
import type { Source } from "@cadenza/app-state";
import { loadUnsavedCanvases } from "../features/canvas/unsavedCanvases";
import type { SecureStoreLike } from "../lib/session";
import { unsent } from "../lib/unsent";
import { heldFiles } from "../native/heldFiles";

/** The words of a source, and none of the files attached to words that are gone. */
async function loadWords(store: SecureStoreLike, id: string): Promise<void> {
  await unsent.load(store, id);
  // Words that can't be read now may still name them.
  if (!(await unsent.readable(id))) return;
  try {
    const kept = JSON.stringify(unsent.all(id));
    heldFiles.sweep(id, (file) => kept.includes(file));
  } catch {
    // They go the next time.
  }
}

/** Loads the unsent words of each source once. False until those of the first sources are there, so no card opens without them. */
export function useKeptWords(store: SecureStoreLike, sources: readonly Source[] | undefined): boolean {
  const [ready, setReady] = useState(false);
  const [loads] = useState(() => new Map<string, Promise<unknown>>());
  useEffect(() => {
    if (!sources) return;
    for (const { id } of sources) {
      if (!loads.has(id)) loads.set(id, Promise.all([loadWords(store, id), loadUnsavedCanvases(store, id)]));
    }
    // Also those an earlier list began to load.
    void Promise.all(loads.values()).then(() => setReady(true));
  }, [store, sources, loads]);
  return ready;
}
