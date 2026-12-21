/** Whether the `?` list and the command bar are showing; any screen can open them. */
import { useSyncExternalStore } from "react";

function flag(): { set(v: boolean): void; use(): boolean } {
  let open = false;
  const listeners = new Set<() => void>();
  const subscribe = (f: () => void) => {
    listeners.add(f);
    return () => listeners.delete(f);
  };
  return {
    set(v) {
      open = v;
      for (const f of listeners) f();
    },
    use: () => useSyncExternalStore(subscribe, () => open),
  };
}

const keysHelp = flag();
const commandBar = flag();

export const setKeysHelp = keysHelp.set;
export const useKeysHelp = keysHelp.use;
export const setCommandBar = commandBar.set;
export const useCommandBar = commandBar.use;
