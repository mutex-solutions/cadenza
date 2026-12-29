import { useCallback, useEffect, useRef, useState } from "react";
import { followSessions } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useServices, useSync } from "../../app/services.tsx";

/**
 * One artifact from the sync store, saved copy first; opening it, or a change while on screen, marks it
 * read. saved: it is still the copy kept on this device, the server hasn't answered yet. last: as it was last on screen,
 * also after it closed.
 */
export function useArtifactView(id: string): { view?: ThreadView; last?: ThreadView; error: unknown; refresh: () => void; saved: boolean } {
  const { sync, library, onChange } = useServices();
  const view = useSync((s) => s.threads[id]);
  const shown = useRef(view);
  if (view) shown.current = view;
  const last = shown.current?.thread.id === id ? shown.current : undefined;
  const gone = useSync((s) => s.unavailable[id]);
  const [error, setError] = useState<unknown>(null);

  // Marking it read makes a new view with the same posts; an answer of the server has posts of its own.
  const [savedPosts] = useState(() => view?.posts);

  useEffect(() => {
    sync.openThread(id).catch((e: unknown) => setError(e));
  }, [id, sync]);

  useEffect(() => followSessions(sync, id), [id, sync]);

  const posts = view?.posts;
  const unread = view?.thread.unread === true;
  // A refused mark makes the same posts unread again. Only a new answer should trigger another call.
  const marked = useRef<ThreadView["posts"]>(undefined);
  useEffect(() => {
    if (!posts || document.visibilityState === "hidden") return;
    if (!marked.current || (unread && marked.current !== posts)) {
      marked.current = posts;
      void sync.markRead(id);
      library.markSeen(id);
    }
  }, [id, posts, unread, sync, library]);
  useEffect(() => {
    const onVisible = () => {
      const current = sync.getState().threads[id];
      if (document.visibilityState === "visible" && current?.thread.unread) {
        marked.current = current.posts;
        void sync.markRead(id);
        library.markSeen(id);
      }
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, [id, sync, library]);

  // Asks the server again; a load that failed (offline) is tried as if opened anew.
  const refresh = useCallback(() => {
    setError(null);
    const load = sync.getState().threads[id] ? sync.refreshThread(id) : sync.openThread(id);
    void load.catch((e: unknown) => setError(e));
  }, [id, sync]);
  // Its first read got no answer. The server answers again once every screen is told to read again. Asked once: a read
  // without an answer makes the next round, so one that never gets an answer would be asked for with every round.
  const unanswered = !view && error instanceof ApiError && error.offline;
  const again = useRef("");
  useEffect(() => {
    if (!unanswered) return;
    return onChange((e) => {
      if (e || again.current === id) return;
      again.current = id;
      refresh();
    });
  }, [id, unanswered, onChange, refresh]);
  // It can go, and come back when the delete is undone, while this screen stays open.
  return { view, last, error: view ? null : (error ?? gone), refresh, saved: !!savedPosts && view?.posts === savedPosts };
}
