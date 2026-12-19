import { useCallback, useEffect, useState } from "react";
import type { Version } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** Refresh the advertised settings after a mode or sign-in change. */
export function useAdminVersion() {
  const { client } = useServices();
  const [version, setVersion] = useState<Version | null>(null);
  const [error, setError] = useState<unknown>(null);
  const reload = useCallback(() => {
    setError(null);
    setVersion(null);
    client.call("version").then(setVersion, setError);
  }, [client]);
  useEffect(reload, [reload]);
  return { version, error, reload };
}
