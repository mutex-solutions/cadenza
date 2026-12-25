import { useEffect } from "react";
import { AppState } from "react-native";
import type { SourceConn } from "../../app/connections";
import { sendWaiting } from "../../lib/notes/outbox";
import { notePrefs } from "../../native/notePrefs";
import { notes } from "./notes";
import { openNotes } from "./openNotes";
import { sourceAway, sourceLink } from "./sourceLink";

const busy = new Set<string>();

async function send(id: string, conn: SourceConn): Promise<void> {
  // Only a source known to save canvases by itself is sent notes; an older one would take them for drafts.
  if (busy.has(id) || !conn.signedIn || !(await notePrefs.hasNotes(id))) return;
  busy.add(id);
  const store = notes.of(id);
  const still = store.samePerson();
  try {
    await sendWaiting(store, {
      open: (key) => openNotes.has(id, key),
      link: ({ state }) => (state ? sourceLink({ id, name: conn.source.name, client: conn.client }, { state }, still) : undefined),
      away: sourceAway,
    });
  } finally {
    busy.delete(id);
  }
}

/**
 * Sends the notes written without a connection once their source can be reached: when the app starts or comes
 * back, when a source signs in, and when its connection returns.
 */
export function useNoteOutbox(conns: Record<string, SourceConn>): void {
  useEffect(() => {
    const all = () => {
      for (const [id, conn] of Object.entries(conns)) void send(id, conn).catch(() => undefined);
    };
    all();
    const app = AppState.addEventListener("change", (s) => s === "active" && all());
    const stops = Object.entries(conns).map(([id, conn]) => {
      if (!conn.signedIn) return () => undefined;
      let wasOffline = conn.sync.getState().connection === "offline";
      return conn.sync.subscribe(() => {
        const offline = conn.sync.getState().connection === "offline";
        if (wasOffline && !offline) void send(id, conn).catch(() => undefined);
        wasOffline = offline;
      });
    });
    return () => {
      app.remove();
      for (const stop of stops) stop();
    };
  }, [conns]);
}
