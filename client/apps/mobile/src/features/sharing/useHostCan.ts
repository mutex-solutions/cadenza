import { useCallback, useEffect, useState } from "react";
import { HERE_CAN, hostCan, retryDelay, type HostCan } from "@cadenza/app-state";
import { errorText, useApp } from "../../context";

export interface HostAnswer {
  /** Undefined until it answered: nothing is offered then. It is asked again while it can't be reached. */
  can?: HostCan;
  error: string;
  again: () => void;
}

/** What each server said last: the next step of Share starts with it instead of waiting for the same answer. */
const said = new WeakMap<object, Map<string, HostCan>>();

/** What the server that holds a page or a copy can do with it. Nothing is asked without one. here: it is this server, known before it answers. */
export function useHostCan(hostId: string | undefined, here = false): HostAnswer {
  const { client } = useApp();
  const [got, setGot] = useState<{ of?: string; can?: HostCan; error?: string }>({});
  const [tries, setTries] = useState(0);
  useEffect(() => {
    if (hostId === undefined) return;
    let live = true;
    let later: ReturnType<typeof setTimeout> | undefined;
    hostCan(client, hostId).then(
      (can) => {
        said.set(client, new Map(said.get(client)).set(hostId, can));
        if (live) setGot({ of: hostId, can });
      },
      (e: unknown) => {
        if (!live) return;
        setGot({ of: hostId, error: errorText(e) });
        later = setTimeout(() => setTries((n) => n + 1), retryDelay(tries));
      },
    );
    return () => {
      live = false;
      clearTimeout(later);
    };
  }, [client, hostId, tries]);
  const mine = got.of === hostId ? got : {};
  const can = mine.can ?? said.get(client)?.get(hostId ?? "none") ?? (here ? HERE_CAN : undefined);
  return { can, error: can ? "" : (mine.error ?? ""), again: useCallback(() => setTries((n) => n + 1), []) };
}
