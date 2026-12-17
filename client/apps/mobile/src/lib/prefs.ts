/** Small phone preferences kept as text in secure storage, with a fallback when unreadable. */
import type { SecureStoreLike } from "./session";

/** Reads a stored choice, falling back when it is missing, unreadable or no longer offered. */
export async function loadChoice<T extends string>(store: SecureStoreLike, key: string, fallback: T, allowed: readonly T[]): Promise<T> {
  const raw = await store.getItemAsync(key).catch(() => null);
  return raw && (allowed as readonly string[]).includes(raw) ? (raw as T) : fallback;
}

/** Saves a choice; a failed write only leaves the choice unset next time. */
export function saveChoice(store: SecureStoreLike, key: string, value: string): void {
  void store.setItemAsync(key, value).catch(() => undefined);
}
