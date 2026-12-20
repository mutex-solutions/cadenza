import { useSyncExternalStore } from "react";

let open = false;
const listeners = new Set<() => void>();

export function setKeysHelp(v: boolean): void {
  open = v;
  for (const f of listeners) f();
}

export function useKeysHelp(): boolean {
  return useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => open,
  );
}
