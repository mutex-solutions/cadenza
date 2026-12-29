// What runs behind the screens while someone is signed in. It loads after the first screen, outside the first bundle.
import type { Client } from "@cadenza/app-transport";
import { sendKeptShows } from "./notificationShows.ts";
import { sendKeptNotes } from "./sendKeptNotes.ts";
import type { Services } from "./services.tsx";
import { closeSettledQuestions } from "./settledQuestions.ts";
import { startSettingsSync } from "./settingsSync.ts";
import { quietly } from "./staleChunks.ts";

/** Note text a closed editor left in this browser is sent; what the server refuses is named. */
function sendNotes(client: Client, { sources, sync, toaster }: Services): () => void {
  return sendKeptNotes(sync, async () => {
    const m = await quietly(() => import("../features/artifact/note/noteSending.ts"));
    return m.sendAllUnsentNotes(client, sources, (message) => toaster.show(message));
  });
}

export function startBackground(client: Client, services: Services): () => void {
  const stops = [
    sendNotes(client, services),
    startSettingsSync(client, services.sources),
    sendKeptShows(client),
    closeSettledQuestions(client, services.onChange),
  ];
  return () => stops.forEach((stop) => stop());
}
