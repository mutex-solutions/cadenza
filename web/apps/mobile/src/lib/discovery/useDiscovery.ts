/** React hook over discovery: runs while active and cleans up on unmount. */
import { useEffect, useState } from "react";
import { discover, type DiscoveryNative } from "./discover";
import type { DiscoveredServer } from "./protocol";

export interface DiscoveryState {
  servers: DiscoveredServer[];
  /** The native socket failed to start or reported an error; stop promising a scan. */
  failed: boolean;
}

/**
 * Servers announcing themselves on this network while active is true. Takes
 * the native module as an argument so the hook is tested without React Native.
 */
export function useDiscovery(native: DiscoveryNative | null, active: boolean): DiscoveryState {
  const [servers, setServers] = useState<DiscoveredServer[]>([]);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!active) {
      setServers([]);
      setFailed(false);
      return;
    }
    setFailed(false);
    const handle = discover({
      native,
      onServers: setServers,
      onError: (error) => {
        setFailed(true);
        console.warn("LAN discovery failed", error);
      },
    });
    return () => {
      handle.stop();
      setServers([]);
      setFailed(false);
    };
  }, [native, active]);
  return { servers, failed };
}
