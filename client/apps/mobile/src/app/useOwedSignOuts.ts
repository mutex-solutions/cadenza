import { useEffect } from "react";
import { AppState } from "react-native";
import { endOwedSignOuts } from "../lib/owedSignOuts";
import type { SourceStore } from "../lib/sourceStore";

/**
 * Ends the sign-ins a sign-out left on a server that was out of reach: on app start, when the app comes back, and
 * when signedIn changes (someone signed in, so there is a connection).
 */
export function useOwedSignOuts(store: SourceStore, signedIn: string): void {
  useEffect(() => {
    const end = () =>
      void endOwedSignOuts(store, { fetch: (input, init) => globalThis.fetch(input, init), now: Date.now }).catch(() => undefined);
    end();
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") end();
    });
    return () => sub.remove();
  }, [store, signedIn]);
}
