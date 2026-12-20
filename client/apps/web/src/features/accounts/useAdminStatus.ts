import { useCallback, useEffect, useState } from "react";
import type { ServerStatus } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";

/** The server's health and settings (admin-status), read again when reloadKey changes (a mode change). */
export function useAdminStatus(reloadKey: unknown) {
  const { client } = useServices();
  const [status, setStatus] = useState<ServerStatus | null>(null);
  const [error, setError] = useState<unknown>(null);
  const begin = useLatest();
  const reload = useCallback(() => {
    const latest = begin();
    setError(null);
    setStatus(null);
    client.call("admin-status").then(
      (s) => latest() && setStatus(s),
      (e: unknown) => latest() && setError(e),
    );
  }, [client, begin]);
  useEffect(reload, [reload, reloadKey]);
  return { status, error, reload };
}
