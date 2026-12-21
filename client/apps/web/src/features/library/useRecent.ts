import { useSyncExternalStore } from "react";
import type { RecentState } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

/** Recently viewed in this browser; re-renders on every change. */
export function useRecent(): RecentState {
  const { recent } = useServices();
  return useSyncExternalStore(recent.subscribe, recent.getState);
}
