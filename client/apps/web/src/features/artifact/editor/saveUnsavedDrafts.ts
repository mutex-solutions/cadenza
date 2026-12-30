// Saves this browser's unsaved canvas text in the background, at home and in each source that is signed in. App loads
// it only when there is some.
import { saveUnsaved } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { draftsChanged } from "../../../app/drafts.ts";
import type { Services } from "../../../app/services.tsx";
import { HOME } from "../../../app/unsentWords.ts";
import { stillHere } from "../note/noteSending.ts";
import { aloneInBrowser, draftOwner, unsavedDrafts, watchUnsaved } from "./unsavedDrafts.ts";

/** Starts saving; returns how to stop. */
export function saveUnsavedDrafts({ client, sync, sources, toaster }: Services): () => void {
  const running = new Map<string, { client: Client; stop: () => void }>();
  const start = (source: string, at: Pick<Services, "client" | "sync">) => {
    draftOwner(source);
    const stop = saveUnsaved({
      drafts: unsavedDrafts(),
      source,
      client: at.client,
      connection: at.sync,
      alone: async (round) => {
        if (await stillHere(at.client, source)) await aloneInBrowser(round);
      },
      say: (message) => toaster.show(message),
      onSaved: () => {
        watchUnsaved();
        draftsChanged();
      },
    });
    running.set(source, { client: at.client, stop });
  };
  /** Follows the sources: one that signs in again has a new client. */
  const follow = () => {
    for (const [source, r] of running) {
      if (source === HOME || sources.scope(source)?.client === r.client) continue;
      r.stop();
      running.delete(source);
    }
    for (const { source } of sources.getState().sources) {
      const scope = sources.scope(source.id);
      if (scope && !running.has(source.id)) start(source.id, scope);
    }
  };
  start(HOME, { client, sync });
  follow();
  const off = sources.subscribe(follow);
  return () => {
    off();
    for (const r of running.values()) r.stop();
  };
}
