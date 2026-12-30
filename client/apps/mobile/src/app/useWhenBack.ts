import { useEffect, useEffectEvent, useState } from "react";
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

/** Reconnecting does not send a draft. Clear its warning when the draft changes instead. */
export function useSendError(said: string): [line: string, set: (e: unknown) => void] {
  const [error, setError] = useState<unknown>("");
  const clear = useEffectEvent(() => {
    if (error instanceof ApiError && error.offline) setError("");
  });
  useEffect(() => clear(), [said]);
  return [error ? errorText(error) : "", setError];
}
