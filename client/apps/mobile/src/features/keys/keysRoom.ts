/**
 * The height the group of keys of each source had in the library when it was last there. It is kept from the first moment
 * of the next visit, so that the rows below stay where they are when the group comes.
 */
import { useEffect, useSyncExternalStore } from "react";
import type { SecureStoreLike } from "../../lib/session";
import { keysRoomKey } from "../../lib/storeKeys";
import { secureStore } from "../../native/secureStore";

/** Held outside the library, which unmounts while something of it is open. @internal Exported for its tests. */
export class KeysRoom {
  private readonly rooms = new Map<string, number>();
  private readonly read = new Set<string>();
  private readonly listeners = new Set<() => void>();
  private readonly store: SecureStoreLike;

  constructor(store: SecureStoreLike) {
    this.store = store;
  }

  subscribe = (tell: () => void): (() => void) => {
    this.listeners.add(tell);
    return () => void this.listeners.delete(tell);
  };

  /** 0 when no key was in use. */
  of = (source: string): number => this.rooms.get(source) ?? 0;

  async load(source: string): Promise<void> {
    if (this.read.has(source)) return;
    this.read.add(source);
    const height = Number(await this.store.getItemAsync(keysRoomKey(source)).catch(() => null)) || 0;
    // What was measured meanwhile is newer.
    if (height && !this.rooms.has(source)) this.set(source, height);
  }

  async keep(source: string, height: number): Promise<void> {
    const old = this.rooms.get(source);
    if (old === height) return;
    this.set(source, height);
    const key = keysRoomKey(source);
    await (height ? this.store.setItemAsync(keysRoomKey(source), String(height)) : this.store.deleteItemAsync(key)).catch(() => undefined);
  }

  private set(source: string, height: number): void {
    this.rooms.set(source, height);
    this.listeners.forEach((tell) => tell());
  }
}

const rooms = new KeysRoom(secureStore);

export function useKeysRoom(source: string): { room: number; keep: (height: number) => void } {
  const room = useSyncExternalStore(rooms.subscribe, () => rooms.of(source));
  useEffect(() => void rooms.load(source), [source]);
  return { room, keep: (height) => void rooms.keep(source, height) };
}
