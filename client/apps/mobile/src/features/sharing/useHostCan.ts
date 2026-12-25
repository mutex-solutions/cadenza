import { useEffect, useState } from "react";
import { hostCan } from "@cadenza/app-state";
import { useApp } from "../../context";

/** What the server that holds a page can do with it; undefined while it isn't known. */
export function useHostCan(hostId: string | undefined): { setPages: boolean; tell: boolean } | undefined {
  const { client } = useApp();
  const [known, setKnown] = useState<{ hostId: string; can: { setPages: boolean; tell: boolean } }>();
  useEffect(() => {
    if (hostId === undefined) return;
    let live = true;
    hostCan(client, hostId).then(
      (can) => live && setKnown({ hostId, can }),
      () => undefined,
    );
    return () => void (live = false);
  }, [client, hostId]);
  return known?.hostId === hostId ? known?.can : undefined;
}
