/**
 * Connecting this source to a Public source by code, never a pasted key: it starts the connection, then asks the
 * source until its owner confirms the same code there. A failed check is tried again, waiting longer each time, so
 * one lost answer never strands a code that was already confirmed. One that says the connection can't finish ends it.
 */
import { useEffect, useState } from "react";
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { connectionEnded } from "@cadenza/app-state";
import { errorText, useApp } from "../../context";

export const HOSTED_WEB_URL = "https://cadenza.mutex.solutions";

/** onConnected must keep its identity between renders: it restarts the wait when it changes. */
export function useConnect(onConnected: () => void, pollMs: number) {
  const { client } = useApp();
  const [conn, setConn] = useState<ConnectionStart>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [to, setTo] = useState("");
  const [misses, setMisses] = useState(0);
  const [nudge, setNudge] = useState(0);
  const [ended, setEnded] = useState(false);
  async function start(url: string): Promise<boolean> {
    setTo(url);
    setBusy(true);
    setError("");
    try {
      setConn(await client.call("connection-start", { body: { url } }));
      return true;
    } catch (e) {
      setError(errorText(e));
      return false;
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    if (conn?.status !== "pending" || ended) return;
    const t = setTimeout(
      () => {
        client.call("connection-status", { params: { id: conn.id } }).then(
          (next) => {
            setError("");
            setMisses(0);
            setConn(next);
            if (next.status === "connected") onConnected();
          },
          (e: unknown) => {
            setError(errorText(e));
            setEnded(connectionEnded(e));
            setMisses((m) => m + 1);
          },
        );
      },
      pollMs * 2 ** Math.min(misses, 3),
    );
    return () => clearTimeout(t);
  }, [client, conn, pollMs, onConnected, misses, nudge, ended]);
  const checkAgain = () => {
    setError("");
    setMisses(0);
    setNudge((n) => n + 1);
  };
  const reset = () => {
    setConn(undefined);
    setEnded(false);
    setError("");
    setMisses(0);
  };
  return { conn, hosted: to === HOSTED_WEB_URL, start, busy, error, failed: misses > 0, ended, checkAgain, reset };
}
