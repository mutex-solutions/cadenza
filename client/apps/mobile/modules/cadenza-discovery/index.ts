// JavaScript side of the cadenza-discovery native module; null where it isn't
// built (web, tests), and discovery is then quietly unavailable.
import { requireOptionalNativeModule, type EventSubscription } from "expo";

/** The native discovery bridge. */
export interface CadenzaDiscoveryNative {
  start(): void;
  stop(): void;
  addListener(event: "onAnnounce", listener: (announce: unknown) => void): EventSubscription;
  addListener(event: "onError", listener: (error: unknown) => void): EventSubscription;
}

export const nativeDiscovery = requireOptionalNativeModule<CadenzaDiscoveryNative>("CadenzaDiscovery");
