import { useEffect, useRef } from "react";
import { arrivals } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { useShell } from "./shell";

/**
 * Says when someone you always accept shared something, with Open. Where this phone gets the source's notifications,
 * the notification says it already, also while the app is open.
 */
export function useArrivals(open: (link: string) => void): void {
  const { sources, store, news, nav } = useShell();
  const now = useRef({ news, nav, open, list: sources.list });
  now.current = { news, nav, open, list: sources.list };
  const heard = useRef(new WeakMap<Client, ReturnType<typeof arrivals>>()).current;
  useEffect(
    () =>
      sources.onChange?.((id, _kind, e) => {
        const client = sources.conns[id]?.client;
        if (!client || !e || !["copy.shared", "shared.changed", "share.decided"].includes(e.kind)) return;
        let hear = heard.get(client);
        if (!hear) {
          hear = arrivals(
            client,
            ({ text, link, artifact }) =>
              now.current.news(
                text,
                artifact
                  ? () => now.current.nav({ type: "open", source: id, id: artifact })
                  : link
                    ? () => now.current.open(link)
                    : undefined,
              ),
            () => {
              const list = now.current.list ?? [];
              return list.length > 1 ? (list.find((s) => s.id === id)?.name ?? "") : "";
            },
          );
          heard.set(client, hear);
        }
        const say = hear;
        void store.getDevice(id).then(
          (device) => {
            if (!device) say(e);
          },
          () => say(e),
        );
      }),
    [sources, store, heard],
  );
}
