/** What the server that would hold a page can do with it, asked before any of it is offered. */
import { useEffect, useState } from "react";
import { HERE_CAN, hostCan, retryDelay, type HostCan } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

interface Answer {
  /** Undefined until it answered; asked again while it can't be reached. */
  can?: HostCan;
  error?: unknown;
}

/** hostId undefined: there is no such server, and nothing is asked. here: it is this server, known before it answers. */
export function useHostCan(hostId: string | undefined, here = false): Answer & { retry: () => void } {
  const { client } = useServices();
  const [got, setGot] = useState<Answer & { of?: string }>({});
  const [again, setAgain] = useState(0);
  useEffect(() => {
    if (hostId === undefined) return;
    let live = true;
    let later: ReturnType<typeof setTimeout> | undefined;
    hostCan(client, hostId).then(
      (can) => live && setGot({ of: hostId, can }),
      (error: unknown) => {
        if (!live) return;
        setGot({ of: hostId, error });
        later = setTimeout(() => setAgain((n) => n + 1), retryDelay(again));
      },
    );
    return () => {
      live = false;
      clearTimeout(later);
    };
  }, [client, hostId, again]);
  const answer = got.of === hostId ? got : {};
  return { can: answer.can ?? (here ? HERE_CAN : undefined), error: answer.error, retry: () => setAgain((n) => n + 1) };
}
