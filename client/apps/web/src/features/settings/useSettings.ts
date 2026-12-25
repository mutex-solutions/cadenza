import { useEffect, useState, useSyncExternalStore } from "react";
import { SettingsStore, settingsEvent, type SettingsState } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

/** The Settings store for this screen: loaded on open, and again on every machine or access change. */
export function useSettings(): { store: SettingsStore; state: SettingsState } {
  const { client, onChange } = useServices();
  const [store] = useState(() => new SettingsStore(client));
  const state = useSyncExternalStore(store.subscribe, store.getState);
  useEffect(() => {
    void store.load();
    return onChange((e) => {
      if (!e || settingsEvent(e.kind)) void store.reload();
    });
  }, [store, onChange]);
  return { store, state };
}
