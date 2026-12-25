// What runs behind the screens while someone is signed in. It loads after the first screen, outside the first bundle.
import type { Client } from "@cadenza/app-transport";
import { hasUnsentNotes } from "./unsentWords.ts";
import type { Services } from "./services.tsx";
import { startSettingsSync } from "./settingsSync.ts";

/** Canvas text a closed tab left in this browser is sent now, and again when the network is back. */
function sendKeptNotes(client: Client, { sources }: Services): () => void {
  const send = () => {
    if (hasUnsentNotes())
      void import("../features/artifact/note/noteSession.ts").then(
        (m) => m.sendAllUnsentNotes(client, sources),
        () => undefined,
      );
  };
  send();
  window.addEventListener("online", send);
  return () => window.removeEventListener("online", send);
}

export function startBackground(client: Client, services: Services): () => void {
  const stops = [sendKeptNotes(client, services), startSettingsSync(client, services.sources)];
  return () => stops.forEach((stop) => stop());
}
