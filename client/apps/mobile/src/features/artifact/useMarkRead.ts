import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { shouldMarkRead } from "../../lib/inbox";

/** Marks the artifact read when it opens, and again when it changes while on screen; its row loses the new mark. */
export function useMarkRead(id: string, view: ThreadView | undefined): void {
  const { sync, sourceId } = useApp();
  const { library } = useShell().sources;
  // A refused mark restores unread on the same posts. It is not a new arrival.
  const marked = useRef<ThreadView["posts"]>(undefined);
  const posts = view?.posts;
  const unread = view?.thread.unread === true;
  useEffect(() => {
    const check = (resumed = false) => {
      const current = sync.getState().threads[id];
      if (!current || (!resumed && marked.current === current.posts)) return;
      if (
        shouldMarkRead({
          loaded: !!current,
          unread: current.thread.unread === true,
          active: AppState.currentState === "active",
          markedThisOpen: !!marked.current,
        })
      ) {
        marked.current = current.posts;
        void sync.markRead(id);
        library.markSeen(sourceId, id);
      }
    };
    check();
    const sub = AppState.addEventListener("change", (s) => s === "active" && check(true));
    return () => sub.remove();
  }, [sync, sourceId, library, id, posts, unread]);
}
