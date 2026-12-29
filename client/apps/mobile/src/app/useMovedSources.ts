// Servers that send the app to another address: the same one by https is used from then on, another one is offered.
import { useCallback, useRef, useState } from "react";
import { moveSource, sourceId, type Source } from "@cadenza/app-state";
import { addressNow, isItsHttps } from "../lib/addressNow";

/** While a server sends the app on, how long until it is asked again where it is. */
const AGAIN_MS = 30_000;

export function useMovedSources(
  listNow: { readonly current: Source[] },
  change: (next: (now: Source[]) => Source[]) => Promise<void>,
): { movedTo: Record<string, string>; heard: (source: Source, away: boolean) => void } {
  const [movedTo, setMovedTo] = useState<Record<string, string>>({});
  const asked = useRef(new Map<string, number>());
  const say = useCallback((id: string, to: string | undefined) => {
    setMovedTo((all) => {
      const { [id]: _was, ...rest } = all;
      return to === undefined ? rest : { ...rest, [id]: to };
    });
  }, []);
  const said = useRef(movedTo);
  said.current = movedTo;

  const heard = useCallback(
    (source: Source, away: boolean) => {
      const { id, url } = source;
      const isNow = () => listNow.current.some((s) => s.id === id && s.url === url);
      if (!away) {
        if (said.current[id] !== undefined && isNow()) say(id, undefined);
        return;
      }
      if (!isNow() || Date.now() - (asked.current.get(url) ?? -Infinity) < AGAIN_MS) return;
      asked.current.set(url, Date.now());
      void addressNow(url).then(async (to) => {
        if (!isNow()) return;
        const taken = to !== undefined && listNow.current.some((s) => s.id !== id && sourceId(s.url) === sourceId(to));
        if (to === undefined || to === url || taken) return say(id, undefined);
        if (!isItsHttps(url, to)) return say(id, to);
        await change((now) => now.map((s) => (s.id === id && s.url === url ? moveSource(s, to) : s))).catch(() => undefined);
      });
    },
    [listNow, change, say],
  );
  return { movedTo, heard };
}
