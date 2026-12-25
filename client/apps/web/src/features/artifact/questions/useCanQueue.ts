import { useEffect, useState } from "react";
import { askServer } from "@cadenza/app-state";
import { useServices } from "../../../app/services.tsx";

const ASK_AGAIN_MS = 5000;

/**
 * Whether this server takes answers together, Skip and proposals (since 0.3.5); undefined until it has said so. Asked
 * only where something is open, and again while it can't be reached.
 */
export function useCanQueue(ask: boolean): boolean | undefined {
  const { client } = useServices();
  const [can, setCan] = useState<boolean>();
  useEffect(() => {
    if (!ask) return;
    let here = true;
    let later: ReturnType<typeof setTimeout> | undefined;
    const now = async () => {
      const yes = await askServer(client, "questions");
      if (!here) return;
      if (yes === undefined) later = setTimeout(() => void now(), ASK_AGAIN_MS);
      else setCan(yes);
    };
    void now();
    return () => {
      here = false;
      clearTimeout(later);
    };
  }, [client, ask]);
  return can;
}
