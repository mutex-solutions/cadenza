import { useCallback, useEffect, useState } from "react";
import { readVersion } from "@cadenza/app-state";
import type { Version } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";

/** Refresh the advertised settings after a mode or sign-in change. */
export function useAdminVersion() {
  const { client } = useServices();
  const [version, setVersion] = useState<Version | null>(null);
  const [error, setError] = useState<unknown>(null);
  const begin = useLatest();
  const reload = useCallback(() => {
    const latest = begin();
    setError(null);
    setVersion(null);
    // Not askVersion: a request from before the change may still be on its way.
    readVersion(client).then(
      (v) => {
        if (latest()) setVersion(v);
      },
      (e: unknown) => latest() && setError(e),
    );
  }, [client, begin]);
  useEffect(reload, [reload]);
  return { version, error, reload };
}
