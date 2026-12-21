/**
 * Connecting this server to a Public source by code, never a pasted key: it starts the connection, then asks the
 * source until its owner confirms the same code there.
 */
import { useEffect, useState } from "react";
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export const HOSTED_WEB_URL = "https://cadenza.mutex.solutions";

export function useConnection(onConnected: () => void, pollMs: number) {
  const { client } = useServices();
  const [conn, setConn] = useState<ConnectionStart>();
  const start = useAction(async (to: string) => {
    setConn(await client.call("connection-start", { body: { url: to } }));
  });
  const [pollError, setPollError] = useState<unknown>(null);
  useEffect(() => {
    if (conn?.status !== "pending") return;
    const t = setTimeout(() => {
      client.call("connection-status", { params: { id: conn.id } }).then(
        (next) => {
          setConn(next);
          if (next.status === "connected") onConnected();
        },
        (e: unknown) => setPollError(e),
      );
    }, pollMs);
    return () => clearTimeout(t);
  }, [client, conn, pollMs, onConnected]);
  const reset = () => {
    setConn(undefined);
    setPollError(null);
  };
  return { conn, start, pollError, reset };
}
