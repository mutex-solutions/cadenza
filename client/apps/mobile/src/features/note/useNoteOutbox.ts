import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import { ApiError, steadyNow } from "@cadenza/app-transport";
import { retryDelay } from "@cadenza/app-state";
import type { SourceConn } from "../../app/connections";
import { sendWaiting } from "../../lib/notes/outbox";
import { notePrefs } from "../../native/notePrefs";
import { notes } from "./notes";
import { openNotes } from "./openNotes";
import { ownerWrites, noteClosed, sourceAway, sourceLink } from "./sourceLink";

async function send(id: string, conn: SourceConn, retry: (e?: ApiError) => void): Promise<void> {
  // Only a source known to save canvases by itself is sent notes; an older one would take them for drafts.
  if (!conn.signedIn || !(await notePrefs.hasNotes(id))) return;
  const store = notes.of(id);
  const still = store.samePerson();
  await sendWaiting(store, {
    open: (key) => openNotes.has(id, key),
    link: ({ state }) => (state ? sourceLink({ id, name: conn.source.name, client: conn.client }, { state }, still, true) : undefined),
    away: sourceAway,
    closed: noteClosed,
    refused: (e) => {
      if (e instanceof ApiError && e.rateLimited) retry(e);
      else if (ownerWrites(e)) retry();
    },
  });
}

/**
 * Sends the notes written without a connection once their source can be reached: when the app starts or comes
 * back, when a source signs in, and when its connection returns.
 */
export function useNoteOutbox(conns: Record<string, SourceConn>): void {
  const deadlines = useRef(new WeakMap<SourceConn, number>());
  useEffect(() => {
    const jobs = Object.entries(conns)
      .filter(([, conn]) => conn.signedIn)
      .map(([id, conn]) => {
        let live = true;
        let timer: ReturnType<typeof setTimeout> | undefined;
        let attempt = 0;
        let busy = false;
        const retry = (e?: ApiError) => {
          if (!live || (timer && !e)) return;
          clearTimeout(timer);
          const delay = retryDelay(attempt++, e);
          if (e) deadlines.current.set(conn, steadyNow() + delay);
          timer = setTimeout(run, delay);
        };
        function run() {
          clearTimeout(timer);
          const left = (deadlines.current.get(conn) ?? 0) - steadyNow();
          if (left > 0) {
            timer = setTimeout(run, left);
            return;
          }
          timer = undefined;
          if (!live) return;
          if (busy) return retry();
          busy = true;
          void send(id, conn, retry)
            .catch(() => undefined)
            .finally(() => {
              busy = false;
              if (!timer) attempt = 0;
            });
        }
        const waiting = openNotes.onWaiting((place) => {
          if (place === id) retry();
        });
        let wasOffline = conn.sync.getState().connection === "offline";
        const stop = conn.sync.subscribe(() => {
          const offline = conn.sync.getState().connection === "offline";
          if (wasOffline && !offline) run();
          wasOffline = offline;
        });
        run();
        return {
          run,
          stop() {
            live = false;
            clearTimeout(timer);
            waiting();
            stop();
          },
        };
      });
    const app = AppState.addEventListener("change", (s) => {
      if (s === "active") for (const job of jobs) job.run();
    });
    return () => {
      app.remove();
      for (const job of jobs) job.stop();
    };
  }, [conns]);
}
