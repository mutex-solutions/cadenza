// When a person leaves a source of this phone (signed out, their session ended, the source or account was removed, or
// someone else signed in), what the phone shows of them outside that source's own files goes too: their rows in
// Recently viewed, and the notifications still on the screen.
import { useEffect, useRef } from "react";
import { forgetPerson, type RecentStore } from "@cadenza/app-state";
import type { SourceStore } from "../lib/sourceStore";
import { clearNotifications } from "../native/badge";
import type { SourceConn } from "./connections";

export function useForgetPeople(store: Pick<SourceStore, "onLeft">, conns: Record<string, SourceConn>, recent: RecentStore): void {
  const latest = useRef(conns);
  latest.current = conns;
  useEffect(
    () =>
      store.onLeft((id) => {
        const others = Object.values(latest.current).some((c) => c.signedIn && c.source.id !== id);
        forgetPerson(recent, id, others);
        clearNotifications();
      }),
    [store, recent],
  );
}
