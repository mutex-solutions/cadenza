import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { shouldMarkRead } from "../../lib/inbox";

/** Marks the artifact read when it opens, and again when it changes while on screen. */
export function useMarkRead(id: string, view: ThreadView | undefined): void {
  const { sync } = useApp();
  const marked = useRef(false);
  const loaded = view !== undefined;
  const unread = view?.thread.unread === true;
  useEffect(() => {
    const check = () => {
      const t = sync.getState().threads[id]?.thread;
      if (
        shouldMarkRead({
          loaded: !!t,
          unread: t?.unread === true,
          active: AppState.currentState === "active",
          markedThisOpen: marked.current,
        })
      ) {
        marked.current = true;
        void sync.markRead(id);
      }
    };
    check();
    const sub = AppState.addEventListener("change", (s) => s === "active" && check());
    return () => sub.remove();
  }, [sync, id, loaded, unread]);
}
