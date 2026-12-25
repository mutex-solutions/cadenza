import { useCallback, useEffect, useRef, useState } from "react";
import { followSessions } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useServices, useSync } from "../../app/services.tsx";

/**
 * One artifact from the sync store, saved copy first; opening it, or a change while on screen, marks it
 * read. saved: it is still the copy kept on this device, the server hasn't answered yet.
 */
export function useArtifactView(id: string): { view?: ThreadView; error: unknown; refresh: () => void; saved: boolean } {
  const { sync, library } = useServices();
  const state = useSync();
  const view: ThreadView | undefined = state.threads[id];
  const gone: unknown = state.unavailable[id];
  const [error, setError] = useState<unknown>(null);

  // Marking it read makes a new view with the same posts; an answer of the server has posts of its own.
  const [savedPosts] = useState(() => view?.posts);

  useEffect(() => {
    setError(null);
    sync.openThread(id).catch((e: unknown) => setError(e));
  }, [id, sync]);

  useEffect(() => followSessions(sync, id), [id, sync]);

  const loaded = view !== undefined;
  const unread = view?.thread.unread === true;
  const markedOnce = useRef<string | null>(null);
  useEffect(() => {
    if (!loaded || document.visibilityState === "hidden") return;
    if (unread || markedOnce.current !== id) {
      markedOnce.current = id;
      void sync.markRead(id);
      library.markSeen(id);
    }
  }, [id, loaded, unread, sync, library]);
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === "visible" && sync.getState().threads[id]?.thread.unread) {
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
  // It can go, and come back when the delete is undone, while this screen stays open.
  return { view, error: view ? null : (error ?? gone), refresh, saved: !!savedPosts && view?.posts === savedPosts };
}
