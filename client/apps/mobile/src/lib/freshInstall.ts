// A fresh install starts signed out. iOS keeps Keychain items (the secure
// store) after the app is deleted, so without this a reinstall would skip
// the Welcome and silently reuse the old sign-ins: deleting the app must sign
// you out. A marker kept where uninstalling does clear it (iOS user defaults)
// tells a fresh install from an update; only a fresh install wipes.
import { parseSources } from "@cadenza/app-state";
import type { SecureStoreLike } from "./session";
import { PER_SOURCE_KEYS, STORE_KEYS } from "./storeKeys";

/** Whether this install has run before, kept somewhere uninstalling clears. */
export interface InstallMarker {
  has(): Promise<boolean>;
  set(): Promise<void>;
}

/**
 * Every secure-store key this app may have written: the fixed ones, and each
 * per-source key for every source the store lists.
 */
async function everyKey(store: SecureStoreLike): Promise<string[]> {
  const listed = await store.getItemAsync(STORE_KEYS.sources).catch(() => null);
  const ids = listed ? parseSources(listed).map((s) => s.id) : [];
  return [...Object.values(STORE_KEYS), ...ids.flatMap((id) => PER_SOURCE_KEYS.map((k) => k(id)))];
}

/**
 * On a fresh install (no marker), deletes every Cadenza key left in the
 * secure store by an earlier install, then sets the marker; an update keeps
 * everything. Returns whether it wiped. The marker is set only after the
 * wipe, so an interrupted wipe runs again on the next launch.
 */
export async function forgetEarlierInstall(store: SecureStoreLike, marker: InstallMarker): Promise<boolean> {
  if (await marker.has()) return false;
  const keys = await everyKey(store);
  await Promise.all(keys.map((k) => store.deleteItemAsync(k)));
  await marker.set();
  return true;
}
