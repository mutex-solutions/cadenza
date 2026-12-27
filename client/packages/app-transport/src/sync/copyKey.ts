// Sign-out must be able to forget a saved copy without loading the sync engine.
import type { KV } from "../storage.ts";

export const CACHE_KEY = "sync:v1";

export function deleteSavedCopy(storage: KV): Promise<void> {
  return storage.delete(CACHE_KEY);
}
