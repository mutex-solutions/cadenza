/** Binds LAN discovery to the app's native module (modules/cadenza-discovery). */
import { nativeDiscovery } from "../../modules/cadenza-discovery";
import { useDiscovery as useDiscoveryWithNative } from "../lib/discovery/useDiscovery";
import type { DiscoveredServer } from "../lib/discovery/protocol";

/** Servers announcing themselves on this network while active is true. */
export function useDiscovery(active: boolean): DiscoveredServer[] {
  return useDiscoveryWithNative(nativeDiscovery, active);
}
