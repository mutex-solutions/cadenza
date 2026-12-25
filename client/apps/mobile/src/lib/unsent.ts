// The answers and comments written on this phone and not sent yet, by source: a new version of an artifact, another
// screen or closing the app doesn't lose them. They go when the person leaves the source. Nothing here sends them.
import type { Words } from "@cadenza/app-state";
import { KeptMap } from "./keptMap";
import type { SecureStoreLike } from "./session";
import { unsentKey } from "./storeKeys";

const NONE: Words = {};

function parse(value: unknown): Words | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined;
  const words = Object.fromEntries(Object.entries(value).filter(([, v]) => typeof v === "string")) as Record<string, string>;
  // The app closed while they were on their way, so nobody knows if they arrived: they are to be sent again.
  const { sending, ...rest } = words;
  if (!Object.keys(rest).length) return undefined;
  return sending ? { ...rest, failed: "1" } : rest;
}

const kept = new KeptMap<Words>(unsentKey, parse);

export const unsent = {
  read: (source: string, key: string): Words => kept.get(source, key) ?? NONE,
  keep: (source: string, key: string, words: Words): void => kept.set(source, key, Object.values(words).some(Boolean) ? words : undefined),
  /** Everything written for a source and not sent. */
  all: (source: string): [string, Words][] => kept.all(source),
  /** Resolves once the phone has none of them. */
  forget: (source: string): Promise<void> => kept.forget(source),
  /** Changes when a source's words are forgotten. */
  mark: (source: string): number => kept.mark(source),
  /** Brings back what was written for a source before the app closed, and keeps its words in store from now on. */
  load: (store: SecureStoreLike, source: string): Promise<void> => kept.load(store, source),
  /** Whether all of it is here: false when the phone could not read what it has in store. */
  readable: (source: string): Promise<boolean> => kept.readable(source),
  /** Resolves once everything written for a source is in store; fails when it isn't. */
  saved: (source: string): Promise<void> => kept.saved(source),
  subscribe: kept.subscribe,
};
