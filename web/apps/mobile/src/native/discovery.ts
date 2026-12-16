/** Binds LAN discovery to the app's native module (modules/cadenza-discovery). */
import { nativeDiscovery } from "../../modules/cadenza-discovery";
import { useDiscovery as useDiscoveryWithNative, type DiscoveryState } from "../lib/discovery/useDiscovery";

/** Servers announcing themselves on this network while active is true. */
export function useDiscovery(active: boolean): DiscoveryState {
  return useDiscoveryWithNative(nativeDiscovery, active);
}
