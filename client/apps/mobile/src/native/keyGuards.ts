/**
 * The phone's own unlock and its block on screenshots, where a build of the app has the parts for them. An update over
 * the air reaches builds without: there both are missing. They are looked up by name when a card asks, never required
 * as packages: a package whose native side is missing throws as its file runs, which leaves the whole app white.
 */
import { requireOptionalNativeModule } from "expo";

interface UnlockPart {
  authenticateAsync?(options: { promptMessage: string; cancelLabel: string }): Promise<{ success: boolean; error?: string }>;
}

interface ScreenPart {
  preventScreenCapture?(): Promise<void>;
  allowScreenCapture?(): Promise<void>;
}

/** The part with this name, or nothing, also where looking for it fails. */
function part<T>(name: string): T | null {
  try {
    return requireOptionalNativeModule<T>(name);
  } catch {
    return null;
  }
}

export const unlockPart = (): UnlockPart | null => part<UnlockPart>("ExpoLocalAuthentication");
export const screenPart = (): ScreenPart | null => part<ScreenPart>("ExpoScreenCapture");
