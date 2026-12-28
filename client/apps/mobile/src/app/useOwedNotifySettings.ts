import { useEffect } from "react";
import { AppState } from "react-native";
import type { SyncState } from "@cadenza/app-transport";
import { sendNotifySettings } from "../lib/notifySettings";
import type { SourceStore } from "../lib/sourceStore";
import type { SourceConn } from "./connections";

const answers = ({ connection }: Pick<SyncState, "connection">) => connection === "live" || connection === "polling";

/**
 * Brings each server the notification settings it was out of reach for: on app start, after sign-in, when the app comes
 * back and when the server answers again. Opening a page never does.
 */
export function useOwedNotifySettings(conns: Record<string, SourceConn>, store: SourceStore): void {
  useEffect(() => {
    const all = Object.values(conns).filter((c) => c.signedIn);
    const send = (c: SourceConn) => void sendNotifySettings(store, c.source.id, c.client).catch(() => undefined);
    all.forEach(send);
    const heard = all.map((c) => {
      let here = answers(c.sync.getState());
      return c.sync.subscribe((s) => {
        const was = here;
        here = answers(s);
        if (here && !was) send(c);
      });
    });
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") all.forEach(send);
    });
    return () => {
      heard.forEach((stop) => stop());
      sub.remove();
    };
  }, [conns, store]);
}
