import { useCallback, useEffect } from "react";
import { ApiError } from "@cadenza/app-transport";
import { useSync } from "../../app/services.tsx";

/** Whether the server answers now. */
export const useServerHere = (): boolean => useSync((s) => s.connection === "live" || s.connection === "polling");

/** Runs once the server answers, and each time the connection is back. back stays the same function. */
export function useWhenBack(back: () => void): void {
  const here = useServerHere();
  useEffect(() => {
    if (here) back();
  }, [here, back]);
  useEffect(() => {
    window.addEventListener("online", back);
    return () => window.removeEventListener("online", back);
  }, [back]);
}

/** Takes away the line that nothing was sent, once the connection is back. One that stays in doubt stays. */
export function useNotSentGone(setError: (next: (e: unknown) => unknown) => void): void {
  useWhenBack(useCallback(() => setError((e: unknown) => (e instanceof ApiError && e.neverSent ? null : e)), [setError]));
}
