/** The sources and groups you folded by tapping their heading, kept on this phone. */
import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";
import { STORE_KEYS } from "../../lib/storeKeys";
import type { SecureStoreLike } from "../../lib/session";
import { secureStore } from "../../native/secureStore";

/**
 * iOS keeps small values only: past this many folds the oldest opens again.
 * @internal Exported for its tests.
 */
export const FOLDS_KEPT = 24;

function parse(raw: string | null): string[] {
  try {
    const v: unknown = JSON.parse(raw ?? "[]");
    return Array.isArray(v) ? v.filter((k): k is string => typeof k === "string") : [];
  } catch {
    return [];
  }
}

/**
 * Held outside the library, which unmounts while an artifact is open: Back shows the same folds at once.
 * @internal Exported for its tests.
 */
export class FoldStore {
  private keys: readonly string[] = [];
  private loading: Promise<void> | undefined;
  private readonly listeners = new Set<() => void>();
  private readonly store: SecureStoreLike;

  constructor(store: SecureStoreLike) {
    this.store = store;
  }

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => void this.listeners.delete(fn);
  };

  getState = (): readonly string[] => this.keys;

  /** Reads the saved folds once; a tap waits for them. */
  load(): Promise<void> {
    this.loading ??= this.store.getItemAsync(STORE_KEYS.folded).then(
      (raw) => {
        const keys = parse(raw);
        if (keys.length) this.set(keys);
      },
      () => undefined,
    );
    return this.loading;
  }

  async toggle(key: string): Promise<void> {
    await this.load();
    const next = this.keys.includes(key) ? this.keys.filter((k) => k !== key) : [...this.keys, key].slice(-FOLDS_KEPT);
    this.set(next);
    await this.store.setItemAsync(STORE_KEYS.folded, JSON.stringify(next)).catch(() => undefined);
  }

  private set(keys: readonly string[]): void {
    this.keys = keys;
    this.listeners.forEach((fn) => fn());
  }
}

const folds = new FoldStore(secureStore);

export function useFolded(): { folded: ReadonlySet<string>; toggle: (key: string) => void } {
  const keys = useSyncExternalStore(folds.subscribe, folds.getState);
  useEffect(() => void folds.load(), []);
  const toggle = useCallback((key: string) => void folds.toggle(key), []);
  return { folded: useMemo(() => new Set(keys), [keys]), toggle };
}
