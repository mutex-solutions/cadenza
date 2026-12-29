// A fresh install starts signed out. iOS keeps Keychain items (the secure
// store) after the app is deleted, so without this a reinstall would skip
// the Welcome and silently reuse the old sign-ins: deleting the app must sign
// you out. A marker kept where uninstalling does clear it (iOS user defaults)
// tells a fresh install from an update; only a fresh install wipes.
import { parseSources } from "@cadenza/app-state";
import type { SecureStoreLike } from "./session";
import { keyPinNames, PER_SOURCE_KEYS, STORE_KEYS } from "./storeKeys";

/** Whether this install has run before, kept somewhere uninstalling clears. */
export interface InstallMarker {
  has(): Promise<boolean>;
  set(): Promise<void>;
}

/** The names of everything the app may have kept, by the lists it keeps of them. */
export async function everyKey(store: SecureStoreLike): Promise<string[]> {
  const listed = await store.getItemAsync(STORE_KEYS.sources).catch(() => null);
  const ids = listed ? parseSources(listed).map((s) => s.id) : [];
  const pins = keyPinNames(await store.getItemAsync(STORE_KEYS.keyPins).catch(() => null));
  return [...Object.values(STORE_KEYS), ...pins, ...ids.flatMap((id) => PER_SOURCE_KEYS.map((k) => k(id)))];
}

/**
 * On a fresh install (no marker), deletes every Cadenza key an earlier install
 * left in the secure store and returns true. The marker is set only after the
 * wipe, so an interrupted wipe runs again on the next launch.
 */
export async function forgetEarlierInstall(store: SecureStoreLike, marker: InstallMarker): Promise<boolean> {
  if (await marker.has()) return false;
  const keys = await everyKey(store);
  // The lists go last: a wipe that was cut short finds the rest by them.
  const lists: string[] = [STORE_KEYS.sources, STORE_KEYS.keyPins];
  await Promise.all(keys.filter((k) => !lists.includes(k)).map((k) => store.deleteItemAsync(k)));
  await Promise.all(lists.map((k) => store.deleteItemAsync(k)));
  await marker.set();
  return true;
}
