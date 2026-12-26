// The library's rows as this browser saw them last, for when the app opens and its server is away.
import type { KeptRows, LibraryKeeper } from "@cadenza/app-state/web";
import type { KV } from "@cadenza/app-transport";
import { read, SIGNED_IN } from "./kept.ts";

const KEY = "library:v1";

interface Saved extends KeptRows {
  /** The sign-in they were kept under. */
  by: string;
}

/** Only the sign-in that kept the rows gets them back: a copy that another tab wrote late, or that could not be deleted, shows to nobody. */
export function keptLibrary(storage: KV): LibraryKeeper & { forget: () => Promise<void> } {
  return {
    load: async () => {
      const saved = await storage.get<Saved>(KEY).catch(() => undefined);
      return saved?.by === read(SIGNED_IN) ? saved : undefined;
    },
    keeping: () => {
      const by = read(SIGNED_IN);
      return (rows) => {
        if (by && by === read(SIGNED_IN)) void storage.set<Saved>(KEY, { ...rows, by }).catch(() => undefined);
      };
    },
    forget: () => storage.delete(KEY),
  };
}
