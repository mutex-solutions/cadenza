// JavaScript side of the cadenza-discovery native module. On devices without
// the module (web, tests, unsupported builds) it is null and discovery is
// quietly unavailable.
import { requireOptionalNativeModule, type EventSubscription } from "expo";

/** The native bridge: start and stop discovery, and hear every announce. */
export interface CadenzaDiscoveryNative {
  start(): void;
  stop(): void;
  addListener(event: "onAnnounce", listener: (announce: unknown) => void): EventSubscription;
}

/** The native module, or null where it isn't built. */
export const nativeDiscovery = requireOptionalNativeModule<CadenzaDiscoveryNative>("CadenzaDiscovery");
