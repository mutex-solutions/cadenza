// Forgets everything one account left in this browser and in this page. Used only when someone else signs in, another
// server is at the address or the account is deleted. How the browser looks and behaves (theme, text size, keys, grouping)
// is nobody's content: it stays.
import { forgetPictures } from "@cadenza/app-state";
import { forgetAgentPublishing } from "@cadenza/app-state/web";
import { forgetUnsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { keepKeysRoom } from "../features/keys/room.tsx";
import { forgetRequests } from "../features/sharing/requestsWait.ts";
import { fileResolver } from "./files.ts";
import { ACCOUNT_KEY, SAVES_KEY, write } from "./kept.ts";
import { everythingSeenPref, notesStartPref } from "./notePrefs.ts";
import { showsSending } from "./notificationShows.ts";
import { foldedPref, shareDestPref, syncNewCopiesPref } from "./prefs.ts";
import type { Services } from "./services.tsx";
import { endSearches } from "./searchAddress.ts";
import { forgetSync } from "./settingsSync.ts";
import { dropTraces } from "./signedOut.ts";
import { OLD_SERVER_NOTICE } from "./unsentStore.ts";
import { forgetWords, HOME, kept, placeOf, readOwn } from "./unsentWords.ts";

/** How long it says that words wait for another server: another screen may come first. */
const SAID_MS = 15_000;

/** A replacement home keeps the other servers signed out. Only the same account keeps the old home's words. */
export async function forgetAccount(services: Services, replacement?: string, wordsStay = false): Promise<void> {
  const waits = wordsStay && kept(placeOf(HOME)).some((k) => readOwn(HOME, k) !== null);
  const { client, library, recent, sources, sync } = services;
  // Signed in over the one before, as an emailed link does, nobody signed out.
  endSearches();
  services.resolveFile = fileResolver(client);
  forgetAgentPublishing(client);
  recent.show(false);
  recent.clear();
  forgetUnsavedDrafts(!!replacement);
  if (replacement && !wordsStay) forgetWords(HOME);
  write(SAVES_KEY, null);
  // The next person hasn't seen that agents can read along, nor chosen that they see new notes.
  everythingSeenPref.set(false);
  notesStartPref.set("owner");
  forgetSync();
  showsSending(client).forget();
  forgetPictures(client);
  forgetRequests(client);
  keepKeysRoom(0);
  foldedPref.set("");
  shareDestPref.set("");
  syncNewCopiesPref.set(false);
  sources.forgetDevice(replacement);
  library.stop();
  // A server that is not set up yet turned nobody away, so nothing of the one before has gone.
  if (replacement) void dropTraces(true);
  await sync.clear();
  // Last, as emptying takes messages down.
  if (waits) services.toaster.show(OLD_SERVER_NOTICE, undefined, SAID_MS);
}

/** The account was deleted: nobody comes back for its things. */
export async function forgetDeletedAccount(services: Services): Promise<void> {
  await forgetAccount(services);
  write(ACCOUNT_KEY, null);
}
