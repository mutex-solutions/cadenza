// This phone's unsaved canvas text (UnsavedDrafts), by source, kept until it is saved, also when the app closes. It
// goes when the person leaves the source.
import { UnsavedDrafts } from "@cadenza/app-state";
import { KeptMap } from "../../lib/keptMap";
import type { SecureStoreLike } from "../../lib/session";
import { unsavedCanvasKey } from "../../lib/storeKeys";
import { randomBytes } from "../../native/randomBytes";

const kept = new KeptMap<string>(unsavedCanvasKey, (v) => (typeof v === "string" ? v : undefined));

export const unsavedCanvases = new UnsavedDrafts(
  {
    all: (source) => kept.all(source),
    put(source, slot, text) {
      kept.set(source, slot, text);
      return true;
    },
    remove: (source, slot) => kept.set(source, slot, undefined),
  },
  randomBytes,
);

/**
 * The texts a source has on the phone.
 * @internal Exported for its tests.
 */
export const unsavedOnPhone = (source: string): string[] =>
  kept.all(source).map(([, text]) => (JSON.parse(text) as { content: { body: string } }).content.body);

/** Brings back a source's text from before the app closed, and keeps it in store from now on. */
export const loadUnsavedCanvases = (store: SecureStoreLike, source: string): Promise<void> => kept.load(store, source);

const listeners = new Set<() => void>();

/** Calls f when text was saved in the background: the drafts shown are out of date. Returns the unsubscribe. */
export function onCanvasSaved(f: () => void): () => void {
  listeners.add(f);
  return () => void listeners.delete(f);
}

export const canvasSaved = (): void => listeners.forEach((f) => f());

/** The person left the source. Resolves once the phone has none of it. */
export function forgetUnsavedCanvases(source: string): Promise<void> {
  unsavedCanvases.forget(source);
  return kept.forget(source);
}
