/** Runs the fresh-install wipe before anything reads the secure store. */
import { useEffect, useState } from "react";
import { forgetEarlierInstall, type InstallMarker } from "../lib/freshInstall";
import type { SecureStoreLike } from "../lib/session";

/** False until the check is done; the app shows nothing until then. */
export function useInstallCheck(store: SecureStoreLike, marker: InstallMarker): boolean {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    let live = true;
    forgetEarlierInstall(store, marker)
      .catch((err: unknown) => console.warn("Couldn't clear an earlier install's sign-ins", err))
      .finally(() => live && setReady(true));
    return () => {
      live = false;
    };
  }, [store, marker]);
  return ready;
}
