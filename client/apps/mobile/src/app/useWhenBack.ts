import { useCallback, useEffect, useState } from "react";
import { ApiError } from "@cadenza/app-transport";
import { errorText, useSync } from "../context";

/** Whether the source answers now. */
export function useSourceHere(): boolean {
  const { connection } = useSync();
  return connection === "live" || connection === "polling";
}

/** Runs once the source answers, and each time the connection is back. back stays the same function. */
export function useWhenBack(back: () => void): void {
  const here = useSourceHere();
  useEffect(() => {
    if (here) back();
  }, [here, back]);
}

/** Why words didn't go, as a line. That nothing was sent goes away once the connection is back; what stays in doubt stays. */
export function useSendError(): [line: string, set: (e: unknown) => void] {
  const [error, setError] = useState<unknown>("");
  useWhenBack(useCallback(() => setError((e: unknown) => (e instanceof ApiError && e.neverSent ? "" : e)), []));
  return [error ? errorText(error) : "", setError];
}
