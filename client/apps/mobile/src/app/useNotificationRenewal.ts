import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import { keysKnown, whenKeysKnown } from "@cadenza/app-state/keys/switch";
import { devicesOf, type SourceStore } from "../lib/sourceStore";
import { ensureNotifications } from "../native/notifications";
import type { SourceConn } from "./connections";

/** What a source last said about keys for agents. changed: it said something else while a renewal was under way. */
interface Offer {
  keys: boolean;
  changed: boolean;
}

/**
 * Renews each signed-in source's push registration on app start, after sign-in, when the app comes back, and when the
 * source says something else about keys for agents than this phone registered with.
 */
export function useNotificationRenewal(conns: Record<string, SourceConn>, store: SourceStore): void {
  const running = useRef(new Map<string, { conn: SourceConn; signIn: number }>());
  const offers = useRef(new WeakMap<SourceConn, Offer>());
  /** The connections as they are when a renewal ends; none once this is gone. */
  const now = useRef<Record<string, SourceConn>>({});
  useEffect(() => {
    now.current = conns;
    const renew = (conn: SourceConn) => {
      const id = conn.source.id;
      if (!conn.signedIn || running.current.has(id)) return;
      const began = { conn, signIn: store.signInOf(id) };
      running.current.set(id, began);
      const offered = offers.current.get(conn);
      if (offered) offered.changed = false;
      void ensureNotifications(conn.client, devicesOf(store, id))
        .catch(() => undefined) // background upkeep: offline now; the next start or foreground retries
        .finally(() => {
          running.current.delete(id);
          const current = now.current[id];
          // Somebody signed in meanwhile, or the source got another connection: theirs waited for this one to end.
          if (current && (current !== conn || store.signInOf(id) !== began.signIn)) return renew(current);
          // Only after a change, so one that failed is not tried over and over.
          const offer = current && offers.current.get(current);
          if (!current || !offer?.changed) return;
          offer.changed = false;
          renewIfOther(current);
        });
    };
    /** Renews when this phone registered with something else than the source says now. */
    const renewIfOther = (conn: SourceConn) => {
      const id = conn.source.id;
      void store.getDevice(id).then(
        (saved) => {
          const offer = offers.current.get(conn);
          const keys = keysKnown(conn.client, conn.source.url);
          if (!saved || !offer || keys === undefined || !!saved.keys === keys || now.current[id] !== conn) return;
          if (running.current.has(id)) offer.changed = true;
          else renew(conn);
        },
        () => undefined,
      );
    };
    const all = Object.values(conns);
    all.forEach(renew);
    const heard = all.map((conn) =>
      whenKeysKnown(conn.client, conn.source.url, (keys) => {
        if (keys === undefined || !conn.signedIn) return;
        const was = offers.current.get(conn);
        const busy = running.current.has(conn.source.id);
        offers.current.set(conn, { keys, changed: busy && (!!was?.changed || was?.keys !== keys) });
        if (!busy) renewIfOther(conn);
      }),
    );
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") all.forEach(renew);
    });
    return () => {
      now.current = {};
      heard.forEach((stop) => stop());
      sub.remove();
    };
  }, [conns, store]);
}
