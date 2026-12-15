import { useSyncExternalStore } from "react";

let open = false;
const listeners = new Set<() => void>();

/** Opens or closes the `?` list of keys. */
export function setKeysHelp(v: boolean): void {
  open = v;
  for (const f of listeners) f();
}

/** Whether the `?` list is open. */
export function useKeysHelp(): boolean {
  return useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => open,
  );
}
