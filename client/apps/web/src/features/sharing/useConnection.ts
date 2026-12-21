/**
 * Connecting this server to a Public source by code, never a pasted key: it starts the connection, then asks the
 * source until its owner confirms the same code there. A failed check is tried again, waiting longer each time, so
 * one lost answer never strands a code that was already confirmed.
 */
import { useEffect, useState } from "react";
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export const HOSTED_WEB_URL = "https://cadenza.mutex.solutions";

export function useConnection(onConnected: () => void, pollMs: number) {
  const { client } = useServices();
  const [conn, setConn] = useState<ConnectionStart>();
  const [to, setTo] = useState("");
  const start = useAction(async (url: string) => {
    setTo(url);
    setConn(await client.call("connection-start", { body: { url } }));
  });
  const [pollError, setPollError] = useState<unknown>(null);
  const [misses, setMisses] = useState(0);
  const [nudge, setNudge] = useState(0);
  useEffect(() => {
    if (conn?.status !== "pending") return;
    const t = setTimeout(
      () => {
        client.call("connection-status", { params: { id: conn.id } }).then(
          (next) => {
            setPollError(null);
            setMisses(0);
            setConn(next);
            if (next.status === "connected") onConnected();
          },
          (e: unknown) => {
            setPollError(e);
            setMisses((m) => m + 1);
          },
        );
      },
      pollMs * 2 ** Math.min(misses, 3),
    );
    return () => clearTimeout(t);
  }, [client, conn, pollMs, onConnected, misses, nudge]);
  const checkAgain = () => {
    setPollError(null);
    setMisses(0);
    setNudge((n) => n + 1);
  };
  const reset = () => {
    setConn(undefined);
    setPollError(null);
    setMisses(0);
  };
  return { conn, hosted: to === HOSTED_WEB_URL, start, pollError, checkAgain, reset };
}
