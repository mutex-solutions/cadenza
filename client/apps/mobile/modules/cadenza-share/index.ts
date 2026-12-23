// JavaScript side of the cadenza-share native module; null where it isn't built (iOS, tests).
import { requireOptionalNativeModule, type EventSubscription } from "expo";

/** What an Android app shared: its text, and its files as copies this app can read. */
export interface AndroidShare {
  /** The type the sharing app gave the whole share, e.g. "text/plain". */
  type: string | null;
  text: string | null;
  files: { path: string | null; fileName: string | null; mimeType: string | null; size: number | null; unreadable: boolean }[];
}

interface CadenzaShareNative {
  /** What was shared and not taken yet; null when there is nothing. */
  take(): Promise<AndroidShare | null>;
  addListener(event: "onShare", listener: () => void): EventSubscription;
}

export const nativeShare = requireOptionalNativeModule<CadenzaShareNative>("CadenzaShare");
