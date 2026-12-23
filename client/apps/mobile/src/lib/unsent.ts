// The answers and comments written on this phone and not sent yet, by source, kept while the app runs: a new version
// of an artifact or another screen doesn't lose them. They go when the person leaves the source.
import type { Words } from "@cadenza/app-state";

const NONE: Words = {};
const sources = new Map<string, Map<string, Words>>();
const listeners = new Set<() => void>();

function changed(): void {
  for (const f of listeners) f();
}

export const unsent = {
  read: (source: string, key: string): Words => sources.get(source)?.get(key) ?? NONE,
  keep(source: string, key: string, words: Words): void {
    const of = sources.get(source) ?? new Map<string, Words>();
    sources.set(source, of);
    if (Object.values(words).some(Boolean)) of.set(key, words);
    else of.delete(key);
    changed();
  },
  forget(source: string): void {
    if (sources.delete(source)) changed();
  },
  subscribe(f: () => void): () => void {
    listeners.add(f);
    return () => void listeners.delete(f);
  },
};
