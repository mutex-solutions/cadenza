import { useEffect } from "react";
import { whenHas } from "@cadenza/app-state";
import type { SourceStore } from "../lib/sourceStore";
import { notePrefs } from "../native/notePrefs";
import type { SourceConn } from "./connections";

/**
 * Remembers of each signed-in source whether it has notes, every time its server says what it can do: from the sign-in
 * on, so a new note opens without a connection before any other did. No answer changes nothing.
 */
export function useNotesHeard(conns: Record<string, SourceConn>, store: Pick<SourceStore, "signInOf">): void {
  useEffect(() => {
    const stops = Object.entries(conns).flatMap(([id, c]) => {
      if (!c.signedIn) return [];
      const signIn = store.signInOf(id);
      return whenHas(c.client, "notes", (has) => {
        // An answer that comes after the sign-out is not kept: what was known went with it.
        if (store.signInOf(id) === signIn) notePrefs.setHasNotes(id, has);
      });
    });
    return () => stops.forEach((stop) => stop());
  }, [conns, store]);
}
