// Forgets everything one account left in this browser and in this page. Used only when someone else signs in, another
// server is at the address or the account is deleted. How the browser looks and behaves (theme, text size, keys, grouping)
// is nobody's content: it stays.
import { forgetPictures } from "@cadenza/app-state";
import { forgetAgentPublishing } from "@cadenza/app-state/web";
import { forgetUnsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { keepKeysRoom } from "../features/keys/room.tsx";
import { forgetRequests } from "../features/sharing/requestsWait.ts";
import { fileResolver } from "./files.ts";
import { ACCOUNT_KEY, FEATURES, PERSON_KEY, plainAddress, read, SAVES_KEY, TOLD_KEY, write, type Person } from "./kept.ts";
import { everythingSeenPref, notesStartPref } from "./notePrefs.ts";
import { OWED_KEY } from "../features/sources/sourcesKept.ts";
import { showsSending } from "./notificationShows.ts";
import { foldedPref, shareDestPref, syncNewCopiesPref } from "./prefs.ts";
import type { Services } from "./services.tsx";
import { endSearches } from "./searchAddress.ts";
import { forgetSync } from "./settingsSync.ts";
import { dropTraces } from "./signedOut.ts";
import { OLD_SERVER_NOTICE } from "./unsentStore.ts";
import { HOME, kept, placeOf, readOwn, SERVERS } from "./unsentWords.ts";

/** How long it says that words wait for another server: another screen may come first. */
const SAID_MS = 15_000;

/**
 * Whether who signs in at another server is surely the person before: both servers are Local, or both confirmed the same
 * address. An older version kept nothing of who it was: then a Local server is enough, as it has one person, and nobody
 * loses unsent words by an update. What can't be read, or is of another account or server, is not sure.
 */
function isSurely(now: Person): boolean {
  const last = read(PERSON_KEY);
  if (last === null) return now.mode === "local";
  try {
    const [account, server, mode, email] = JSON.parse(last) as (string | null | undefined)[];
    // A full browser may have kept no name since.
    if (!account || (read(ACCOUNT_KEY) ?? account) !== account || server !== read(SERVERS + HOME)) return false;
    return (mode === "local" && now.mode === mode) || (!!email && email === plainAddress(now.email));
  } catch {
    return false;
  }
}

/**
 * another: another server is at home, and who signs in there. For surely the same person the other servers stay in the
 * list, signed out, and so do the words for every server. Anybody else starts with nothing.
 */
export async function forgetAccount(services: Services, another?: { account: string; person: Person }): Promise<void> {
  const stays = another && isSurely(another.person) ? another.account : undefined;
  const waits = !!stays && kept(placeOf(HOME)).some((k) => readOwn(HOME, k) !== null);
  const { client, library, recent, sources, sync } = services;
  // Signed in over the one before, as an emailed link does, nobody signed out.
  endSearches();
  services.resolveFile = fileResolver(client);
  forgetAgentPublishing(client);
  recent.show(false);
  recent.clear();
  forgetUnsavedDrafts(!!stays);
  // Nobody's from here on, but not gone: should this fail halfway, the next try must not take it for never kept.
  if (!stays) write(PERSON_KEY, "[]");
  // The new account can have the name of the one before, whose sign-outs would then still be sent.
  if (another && !stays) write(OWED_KEY, null);
  write(SAVES_KEY, null);
  write(TOLD_KEY, null);
  // Another server may be here now.
  for (const k of kept(FEATURES)) write(k, null);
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
  sources.forgetDevice(stays);
  library.stop();
  // A server that is not set up yet turned nobody away, so nothing of the one before has gone.
  if (another) void dropTraces(true);
  await sync.clear();
  // Last, as emptying takes messages down.
  if (waits) services.toaster.show(OLD_SERVER_NOTICE, undefined, SAID_MS);
}

/** The account was deleted: nobody comes back for its things. */
export async function forgetDeletedAccount(services: Services): Promise<void> {
  await forgetAccount(services);
  write(PERSON_KEY, null);
  write(ACCOUNT_KEY, null);
}
