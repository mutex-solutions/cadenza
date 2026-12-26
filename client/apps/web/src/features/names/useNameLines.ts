/** One name line for each card of a list, kept while the list is on the screen. */
import { useCallback, useRef } from "react";
import { NameLine } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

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
