import { useEffect, useRef } from "react";
import { arrivals, comingIn, type Source } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { errorText } from "../context";
import { useShell } from "./shell";

/** The source's name, or "" while it is the only one. */
const placeName = (list: readonly Source[] = [], id: string): string =>
  list.length > 1 ? (list.find((s) => s.id === id)?.name ?? "") : "";

/**
 * Says when someone you always accept shared something, with Open. Where this phone gets the source's notifications,
 * the notification says it already, also while the app is open. That your own @name in a text invited somebody has no
 * notification, so it is always said, with Undo.
 */
export function useArrivals(open: (link: string) => void): void {
  const { sources, store, news, toast, nav } = useShell();
  const now = useRef({ news, toast, nav, open, list: sources.list });
  now.current = { news, toast, nav, open, list: sources.list };
  const heard = useRef(new WeakMap<Client, ReturnType<typeof arrivals>>()).current;
  const byName = useRef(new WeakMap<Client, ReturnType<typeof comingIn>>()).current;
  useEffect(
    () =>
      sources.onChange?.((id, _kind, e) => {
        const client = sources.conns[id]?.client;
        if (client && e?.kind === "sharing.changed" && e.ref === e.thread) {
          let own = byName.get(client);
          if (!own) {
            own = comingIn(
              client,
              ({ text, undo }) =>
                undo &&
                now.current.news(text, undefined, () => {
                  undo().then(now.current.toast, (err: unknown) => now.current.toast(errorText(err)));
                }),
              () => placeName(now.current.list, id),
            );
            byName.set(client, own);
          }
          return own(e);
        }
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
            () => placeName(now.current.list, id),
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
    [sources, store, heard, byName],
  );
}
