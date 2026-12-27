import { useCallback, useState, useSyncExternalStore } from "react";
import type { Client } from "@cadenza/app-transport";
import { followKeys, keysKnown } from "@cadenza/app-state/keys/switch";
import { keyScreens } from "./switch.ts";

type Screens = Parameters<Parameters<typeof keyScreens>[0]>[0];

/** The screens about keys for the source on show; null where it offers none. url: its address, once they may show. */
export function useKeyScreens(client: Pick<Client, "call">, url: string | undefined): { screens: Screens; loading: boolean } {
  const [screens, setScreens] = useState<Screens>(null);
  const [keys] = useState(() => keyScreens(setScreens));
  const follow = useCallback((tell: () => void) => followKeys(client, url ?? null, keys, tell), [client, url, keys]);
  const offered = useSyncExternalStore(follow, () => url !== undefined && !!keysKnown(client, url));
  return { screens: offered ? screens : null, loading: offered && !screens };
}
