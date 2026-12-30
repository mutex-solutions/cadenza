/** What other apps share into Cadenza: modules/cadenza-share on Android, expo-share-intent's extension on iOS. */
import { useCallback, useEffect, useState } from "react";
import { Platform } from "react-native";
import { useShareIntent } from "expo-share-intent";
import { nativeShare } from "../../modules/cadenza-share";
import type { Shared } from "../features/upload/shared";
import { sharedFiles } from "./sharedFiles";

/** A share that waits to be handled. */
export interface SharedIn {
  /** What was shared; null when nothing waits. */
  shared: Shared | null;
  /** Something was shared and could not be read at all. */
  failed: boolean;
  /** Forgets it, once handled. */
  reset: () => void;
}

const NOTHING = { shared: null, failed: false };

function useAndroidShare(): SharedIn {
  const [state, setState] = useState<Omit<SharedIn, "reset">>(NOTHING);
  useEffect(() => {
    if (!nativeShare) return;
    const native = nativeShare;
    let cancel: (() => void) | undefined;
    const take = () => {
      cancel?.();
      // Leave the intent with Android until its cleanup can run safely.
      if (!sharedFiles.keepFresh()) {
        cancel = sharedFiles.onRelease(take);
        return;
      }
      void native.take().then(
        (s) => s && setState({ shared: s, failed: false }),
        () => setState({ shared: null, failed: true }),
      );
    };
    const sub = native.addListener("onShare", take);
    take();
    return () => {
      cancel?.();
      sub.remove();
    };
  }, []);
  return { ...state, reset: useCallback(() => setState(NOTHING), []) };
}

function useIOSShare(): SharedIn {
  const { hasShareIntent, shareIntent, resetShareIntent, error } = useShareIntent();
  return { shared: hasShareIntent ? shareIntent : null, failed: !!error && !hasShareIntent, reset: resetShareIntent };
}

/** The share that waits, if any. */
export const useSharedIn: () => SharedIn = Platform.OS === "android" ? useAndroidShare : useIOSShare;
