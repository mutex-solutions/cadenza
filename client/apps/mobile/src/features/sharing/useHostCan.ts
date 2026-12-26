import { useCallback, useEffect, useState } from "react";
import { hostCan, type HostCan } from "@cadenza/app-state";
import { errorText, useApp } from "../../context";

export interface HostAnswer {
  /** Undefined until it answered, and when it can't be asked: nothing is offered then. */
  can?: HostCan;
  error: string;
  again: () => void;
}

/** What each server said last: the next step of Share starts with it instead of waiting for the same answer. */
const said = new WeakMap<object, Map<string, HostCan>>();

/** What the server that holds a page or a copy can do with it. Nothing is asked without one. */
export function useHostCan(hostId: string | undefined): HostAnswer {
  const { client } = useApp();
  const [got, setGot] = useState<{ of?: string; can?: HostCan; error?: string }>({});
  const [tries, setTries] = useState(0);
  useEffect(() => {
    if (hostId === undefined) return;
    let live = true;
    hostCan(client, hostId).then(
      (can) => {
        said.set(client, new Map(said.get(client)).set(hostId, can));
        if (live) setGot({ of: hostId, can });
      },
      (e: unknown) => live && setGot({ of: hostId, error: errorText(e) }),
    );
    return () => void (live = false);
  }, [client, hostId, tries]);
  const mine = got.of === hostId ? got : {};
  const can = mine.can ?? said.get(client)?.get(hostId ?? "none");
  return { can, error: can ? "" : (mine.error ?? ""), again: useCallback(() => setTries((n) => n + 1), []) };
}
