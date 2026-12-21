/**
 * Connecting this source to a Public source by code, never a pasted key: it starts the connection, then asks the
 * source until its owner confirms the same code there.
 */
import { useEffect, useState } from "react";
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";

export const HOSTED_WEB_URL = "https://cadenza.mutex.solutions";

/** onConnected must keep its identity between renders: it restarts the wait when it changes. */
export function useConnect(onConnected: () => void, pollMs: number) {
  const { client } = useApp();
  const [conn, setConn] = useState<ConnectionStart>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function start(to: string): Promise<boolean> {
    setBusy(true);
    setError("");
    try {
      setConn(await client.call("connection-start", { body: { url: to } }));
      return true;
    } catch (e) {
      setError(errorText(e));
      return false;
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    if (conn?.status !== "pending") return;
    const t = setTimeout(() => {
      client.call("connection-status", { params: { id: conn.id } }).then(
        (next) => {
          setConn(next);
          if (next.status === "connected") onConnected();
        },
        (e: unknown) => setError(errorText(e)),
      );
    }, pollMs);
    return () => clearTimeout(t);
  }, [client, conn, pollMs, onConnected]);
  const reset = () => {
    setConn(undefined);
    setError("");
  };
  return { conn, start, busy, error, reset };
}
