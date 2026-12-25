/** What the server that would hold a page can do with it, asked before any of it is offered. */
import { useEffect, useState } from "react";
import { hostCan } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

interface Answer {
  /** Undefined until it answered, and when it can't be asked. */
  can?: { setPages: boolean; tell: boolean };
  error?: unknown;
}

/** hostId undefined: there is no such server, and nothing is asked. */
export function useHostCan(hostId: string | undefined): Answer & { retry: () => void } {
  const { client } = useServices();
  const [got, setGot] = useState<Answer & { of?: string }>({});
  const [again, setAgain] = useState(0);
  useEffect(() => {
    if (hostId === undefined) return;
    let live = true;
    hostCan(client, hostId).then(
      (can) => live && setGot({ of: hostId, can }),
      (error: unknown) => live && setGot({ of: hostId, error }),
    );
    return () => {
      live = false;
    };
  }, [client, hostId, again]);
  const answer = got.of === hostId ? got : {};
  return { can: answer.can, error: answer.error, retry: () => setAgain((n) => n + 1) };
}
