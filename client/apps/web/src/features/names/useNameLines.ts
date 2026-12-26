/** One name line for each card of a list, kept while the list is on the screen. */
import { useCallback, useRef, useSyncExternalStore } from "react";
import { NameLine } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

/** What these lines show, as a key: it changes when one comes, goes or says something else, which moves what is below it. */
export function useLinesShown(lines: readonly NameLine[]): string {
  return useSyncExternalStore(
    (changed) => {
      const stop = lines.map((l) => l.subscribe(changed));
      return () => stop.forEach((f) => f());
    },
    () =>
      JSON.stringify(
        lines.map((l) => {
          const { name, open, look, error, names } = l.getState();
          return [name, open, look, error, names];
        }),
      ),
  );
}

export function useNameLines(): (id: string) => NameLine {
  const { client } = useServices();
  const lines = useRef(new Map<string, NameLine>());
  return useCallback(
    (id) => {
      const line = lines.current.get(id) ?? new NameLine(client);
      lines.current.set(id, line);
      return line;
    },
    [client],
  );
}
