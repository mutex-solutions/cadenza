// The opening read belongs to the page, not to the background refreshes of saved artifacts.
import { useCallback, useEffect, useRef, useState } from "react";
import { nextTryIn, retryDelay } from "@cadenza/app-state";
import { ApiError, emptySyncState, type SyncState } from "@cadenza/app-transport";
import type { HomeSync } from "../../app/homeSync.ts";
import { useServices, useSync } from "../../app/services.tsx";

/** The same condition as the line beside Try again. Other sources have a line of their own. */
function away(state: SyncState, error: unknown) {
  return state.connection !== "live" && state.connection !== "polling" && error instanceof ApiError && error.offline;
}

export function useServerAway(error: unknown): boolean {
  const { source } = useServices();
  return useSync((state) => !source && away(state, error));
}

export function useFirstRead(id: string, loaded: boolean) {
  const { sync, onChange, source } = useServices();
  const home = !source;
  const [error, setError] = useState<unknown>(null);
  const open = useRef<() => void>(() => {});

  useEffect(() => {
    const first = opening(sync, id, home, setError);
    const unsubscribe = sync.subscribe((state) => {
      if (state === emptySyncState) first.stop();
      else if (state.threads[id]) first.cancel();
    });
    open.current = first.read;
    first.read();
    return () => {
      unsubscribe();
      first.stop();
    };
  }, [id, sync, home]);

  const refresh = useCallback(() => {
    if (!sync.getState().threads[id]) return open.current();
    setError(null);
    void sync.refreshThread(id).catch((e: unknown) => setError(e));
  }, [id, sync]);

  // A resync may itself follow an unanswered read. Let just one round hurry this page along.
  const unanswered = !loaded && error instanceof ApiError && error.offline;
  const again = useRef("");
  useEffect(() => {
    if (!unanswered) return;
    return onChange((e) => {
      if (e || again.current === id) return;
      again.current = id;
      open.current();
    });
  }, [id, unanswered, onChange]);

  return { error, refresh };
}

/** One request at a time, including the button, the stream and the browser coming online together. */
function opening(sync: HomeSync, id: string, home: boolean, report: (error: unknown) => void) {
  const page = new AbortController();
  let reading = false;
  let attempts = 0;
  let earliest = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  function cancel() {
    clearTimeout(timer);
    document.removeEventListener("visibilitychange", resume);
  }
  function resume() {
    if (navigator.onLine) read();
  }
  function read() {
    if (page.signal.aborted || reading) return;
    cancel();
    if (attempts) {
      const state = sync.getState();
      if (state === emptySyncState || state.threads[id]) return;
      // A reconnect can arrive while hidden or before Retry-After expires.
      if (document.visibilityState === "hidden") {
        document.addEventListener("visibilitychange", resume, { once: true });
        return;
      }
      const wait = earliest - Date.now();
      if (wait > 0) {
        timer = setTimeout(resume, wait);
        return;
      }
    }
    reading = true;
    report(null);
    sync.openThread(id, attempts ? page.signal : undefined).then(() => {
      reading = false;
    }, failed);
  }
  function failed(error: unknown) {
    reading = false;
    if (page.signal.aborted) return;
    report(error);
    if (!home || !(error instanceof ApiError && error.offline)) return;
    earliest = Date.now() + nextTryIn(error, 0);
    const delay = retryDelay(attempts++, error);
    // An open stream can stay quiet throughout an outage. Only this page's first read needs a timer.
    if (away(sync.getState(), error)) {
      timer = setTimeout(() => {
        if (away(sync.getState(), error)) resume();
      }, delay);
    }
  }
  function stop() {
    page.abort();
    cancel();
  }
  return { read, cancel, stop };
}
