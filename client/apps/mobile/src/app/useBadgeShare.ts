import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import type { SourcesLibraryStore } from "@cadenza/app-state";
import type { SourceStore } from "../lib/sourceStore";
import { badgeShares, shareBadges } from "./badge";
import type { SourceConn } from "./connections";

/** Keeps each source's pushes badging the app icon with the total: on every count change and when the app comes back. */
export function useBadgeShare(conns: Record<string, SourceConn>, library: SourcesLibraryStore, store: SourceStore): void {
  const sent = useRef(new Map<string, string>());
  useEffect(() => {
    let last = "";
    const share = (force: boolean) => {
      const libs = library.getState().allLibs.filter((l) => conns[l.source.id]?.signedIn);
      const shares = badgeShares(libs);
      // The library changes often; only new counts, or the app coming back, look the registrations up again.
      const key = JSON.stringify([...shares]);
      if (!force && key === last) return;
      last = key;
      void shareBadges(shares, {
        sent: sent.current,
        deviceOf: async (id) => (await store.getDevice(id))?.deviceId ?? null,
        send: async (id, deviceId, others) => {
          await conns[id]?.client.call("device-badge", { params: { id: deviceId }, body: { others } });
        },
      });
    };
    share(true);
    const unsubscribe = library.subscribe(() => share(false));
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") share(true);
    });
    return () => {
      unsubscribe();
      sub.remove();
    };
  }, [conns, library, store]);
}
