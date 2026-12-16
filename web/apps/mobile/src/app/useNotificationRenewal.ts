import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import type { DeviceRegistrations } from "../lib/pushRegistration";
import type { SourceStore } from "../lib/sourceStore";
import { ensureNotifications } from "../native/notifications";
import type { SourceConn } from "./connections";

/** Renews each signed-in source's push registration on app start, after sign-in, and when the app comes back. */
export function useNotificationRenewal(conns: Record<string, SourceConn>, store: SourceStore): void {
  const running = useRef(new Set<string>());
  useEffect(() => {
    const renew = () => {
      for (const conn of Object.values(conns)) {
        const id = conn.source.id;
        if (!conn.signedIn || running.current.has(id)) continue;
        running.current.add(id);
        const devices: DeviceRegistrations = {
          get: () => store.getDevice(id),
          set: (registration) => store.setDevice(id, registration),
          clear: () => store.clearDevice(id),
        };
        void ensureNotifications(conn.client, devices)
          .catch(() => undefined) // background upkeep: offline now; the next start or foreground retries
          .finally(() => running.current.delete(id));
      }
    };
    renew();
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") renew();
    });
    return () => sub.remove();
  }, [conns, store]);
}
