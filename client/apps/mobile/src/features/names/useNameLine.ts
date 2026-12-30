/** The @name line of one send, accept or allow, and the press under it that makes the name live. */
import { useEffect, useMemo, useSyncExternalStore } from "react";
import { NameLine } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";

/** The line for this source, or for the one it sends through (host). off: nothing here goes to a person. */
export function useNameLine(client: Client | undefined, host = "", off = false, onRead?: (host: string) => void): NameLine | undefined {
  const line = useMemo(() => (client && !off ? new NameLine(client) : undefined), [client, off]);
  useEffect(() => {
    let live = true;
    void line?.load(host).then(() => {
      if (live) onRead?.(host);
    });
    return () => {
      live = false;
    };
  }, [line, host, onRead]);
  return line;
}

const noChanges = () => () => undefined;

export function useNameLineState(line: NameLine | undefined) {
  return useSyncExternalStore(line?.subscribe ?? noChanges, line?.getState ?? (() => undefined));
}

/** Sends with the name the line shows. False: nothing went out, and the line says what to look at. Other failures are thrown. */
export async function sendAs(line: NameLine | undefined, send: (name: { as?: string }) => Promise<unknown>): Promise<boolean> {
  if (line) return !!(await line.go(send));
  await send({});
  return true;
}
