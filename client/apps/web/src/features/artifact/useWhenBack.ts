import { useEffect, useEffectEvent, useSyncExternalStore } from "react";
import { saidIn } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { useSync } from "../../app/services.tsx";
import { subscribeAnswers, useAnswers } from "./cards/answers.ts";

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

/** Whether an error says that nothing was sent, or that it may have gone through. */
export const unanswered = (e: unknown): boolean => e instanceof ApiError && e.offline;

/** Reconnecting does not send a draft. Clear its warnings when the draft changes or the server confirms it. */
export function useUnsentLine(key: string, ...actions: { error: unknown; setError: (error: null) => void }[]): void {
  const answers = useAnswers();
  const said = useSyncExternalStore(subscribeAnswers, () => saidIn(answers.read(key)));
  const clear = useEffectEvent(() => {
    for (const action of actions) if (unanswered(action.error)) action.setError(null);
  });
  useEffect(() => clear(), [said]);
}
