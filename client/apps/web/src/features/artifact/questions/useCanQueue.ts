import { useEffect, useState } from "react";
import { askServer } from "@cadenza/app-state";
import { useServices } from "../../../app/services.tsx";
import { useServerHere } from "../useWhenBack.ts";

const ASK_AGAIN_MS = 5000;

/**
 * Whether this server takes answers together, Skip and proposals (since 0.3.5); undefined until it has said so. Asked
 * only where something is open, and again while it can't be reached (unreached).
 */
export function useCanQueue(ask: boolean): { canQueue: boolean | undefined; unreached: boolean } {
  const { client } = useServices();
  // Asked again at once when it is back, not after the pause.
  const here = useServerHere();
  const [canQueue, setCanQueue] = useState<boolean>();
  const [unreached, setUnreached] = useState(false);
  useEffect(() => {
    if (!ask) return;
    let here = true;
    let later: ReturnType<typeof setTimeout> | undefined;
    const now = async () => {
      const yes = await askServer(client, "questions");
      if (!here) return;
      setUnreached(yes === undefined);
      if (yes === undefined) later = setTimeout(() => void now(), ASK_AGAIN_MS);
      else setCanQueue(yes);
    };
    void now();
    return () => {
      here = false;
      clearTimeout(later);
    };
  }, [client, ask, here]);
  return { canQueue, unreached };
}
