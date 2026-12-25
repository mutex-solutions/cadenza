// This phone's unsaved canvas text (UnsavedDrafts), by source, kept until it is saved, also when the app closes. It
// goes when the person leaves the source.
import { draftKey, UnsavedDrafts } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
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

/** Whether all of a source's text is here: false when the phone could not read what it has in store. */
export const canvasesReadable = (source: string): Promise<boolean> => kept.readable(source);

/**
 * Calls f after the text the phone keeps changed, not in the middle of it: whoever looks while a text is put away would
 * have it there twice. Returns the unsubscribe.
 */
export const onUnsavedChange = (f: () => void): (() => void) => kept.subscribe(() => void Promise.resolve().then(f));

/** Text of a canvas nobody published yet that is only on this phone. */
export interface UnsavedCanvas {
  /** The draft it belongs to; none when it was never saved. */
  draft?: string;
  title: string;
  at: number;
}

/** What the key of a saved draft begins with. */
const DRAFT = "d:";

/** What waits on this phone for a source, one row for each canvas: opening it brings its newest text back. */
export function unsavedNewCanvases(source: string, client: Client): UnsavedCanvas[] {
  const byKey = new Map<string, UnsavedCanvas>();
  for (const { key, draft, at } of unsavedCanvases.waiting(unsavedCanvases.owner(source), client)) {
    const { title } = draft.content;
    if (key === draftKey(undefined, undefined)) byKey.set(key, { title, at });
    else if (key.startsWith(DRAFT)) byKey.set(key, { draft: key.slice(DRAFT.length), title, at });
  }
  return [...byKey.values()];
}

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
