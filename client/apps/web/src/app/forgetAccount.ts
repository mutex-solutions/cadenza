// Forgets everything one account left in this browser and in this page. Loaded only when someone else signs in or the
// account is deleted. How the browser looks and behaves (theme, text size, keys, grouping) is nobody's content: it stays.
import { forgetPictures } from "@cadenza/app-state";
import { forgetAgentPublishing } from "@cadenza/app-state/web";
import { forgetUnsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { forgetRequests } from "../features/sharing/requestsWait.ts";
import { fileResolver } from "./files.ts";
import { ACCOUNT_KEY, SAVES_KEY, write } from "./kept.ts";
import { everythingSeenPref, notesStartPref } from "./notePrefs.ts";
import { showsSending } from "./notificationShows.ts";
import { foldedPref, shareDestPref, syncNewCopiesPref } from "./prefs.ts";
import type { Services } from "./services.tsx";
import { forgetSync } from "./settingsSync.ts";

export async function forgetAccount(services: Services): Promise<void> {
  const { client, library, recent, sources, sync } = services;
  services.resolveFile = fileResolver(client);
  forgetAgentPublishing(client);
  recent.show(false);
  recent.clear();
  forgetUnsavedDrafts();
  write(SAVES_KEY, null);
  // The next person hasn't seen that agents can read along, nor chosen that they see new notes.
  everythingSeenPref.set(false);
  notesStartPref.set("owner");
  forgetSync();
  showsSending(client).forget();
  forgetPictures(client);
  forgetRequests(client);
  foldedPref.set("");
  shareDestPref.set("");
  syncNewCopiesPref.set(false);
  sources.forgetDevice();
  library.stop();
  await sync.clear();
}

/** The account was deleted: nobody comes back for its things. */
export async function forgetDeletedAccount(services: Services): Promise<void> {
  await forgetAccount(services);
  write(ACCOUNT_KEY, null);
}
