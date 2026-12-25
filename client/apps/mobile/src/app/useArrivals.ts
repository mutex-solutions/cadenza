import { useEffect, useRef } from "react";
import { arrivals } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { useShell } from "./shell";

/**
 * Says when someone you always accept shared something, with Open. Where this phone gets the source's notifications,
 * the notification says it already, also while the app is open.
 */
export function useArrivals(open: (link: string) => void): void {
  const { sources, store, news } = useShell();
  const now = useRef({ news, open, list: sources.list });
  now.current = { news, open, list: sources.list };
  const heard = useRef(new WeakMap<Client, ReturnType<typeof arrivals>>()).current;
  useEffect(
    () =>
      sources.onChange?.((id, _kind, e) => {
        const client = sources.conns[id]?.client;
        if (!client || e?.kind !== "copy.shared") return;
        let hear = heard.get(client);
        if (!hear) {
          hear = arrivals(
            client,
            ({ text, link }) => now.current.news(text, link ? () => now.current.open(link) : undefined),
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
