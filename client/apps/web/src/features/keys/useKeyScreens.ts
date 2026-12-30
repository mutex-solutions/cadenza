import { useCallback, useState, useSyncExternalStore } from "react";
import type { Client } from "@cadenza/app-transport";
import { followKeys, keysKnown } from "@cadenza/app-state/keys/switch";
import type { KeyPart } from "./switch.ts";

/** What part has for the source on show; null where it offers no keys. url: its address, once they may show. */
export function useKeyScreens<T extends object>(
  client: Pick<Client, "call">,
  url: string | undefined,
  part: KeyPart<T>,
): { screens: T | null; loading: boolean } {
  const [screens, setScreens] = useState<T | null>(null);
  const [keys] = useState(() => part(setScreens));
  const follow = useCallback((tell: () => void) => followKeys(client, url ?? null, keys, tell), [client, url, keys]);
  const offered = useSyncExternalStore(follow, () => url !== undefined && !!keysKnown(client, url));
  return { screens: offered ? screens : null, loading: offered && !screens };
}
