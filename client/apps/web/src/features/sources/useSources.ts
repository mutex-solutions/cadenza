import { useSyncExternalStore } from "react";
import { useServices } from "../../app/services.tsx";
import type { SourcesState } from "./sourceModel.ts";

/** The other sources and how each is doing; re-renders on every change. */
export function useSources(): SourcesState {
  const { sources } = useServices();
  return useSyncExternalStore(sources.subscribe, sources.getState);
}
