import { useEffect, useState } from "react";
import { forgetEarlierInstall, type InstallMarker } from "../lib/freshInstall";
import type { SecureStoreLike } from "../lib/session";

/** Runs the fresh-install wipe before anything reads the secure store; false until it is done. */
export function useInstallCheck(store: SecureStoreLike, marker: InstallMarker): boolean {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    let live = true;
    forgetEarlierInstall(store, marker)
      // The phone may refuse once, as while it is being unlocked.
      .catch(() => forgetEarlierInstall(store, marker))
      .catch((err: unknown) => console.warn("Couldn't clear an earlier install's sign-ins", err))
      .finally(() => live && setReady(true));
    return () => {
      live = false;
    };
  }, [store, marker]);
  return ready;
}
