/** The session store's keychain (iOS) / keystore (Android) backend, over expo-secure-store. */
import * as SecureStore from "expo-secure-store";
import type { SecureStoreLike } from "../lib/session";
import { staysHere } from "../lib/storeKeys";

export const secureStore: SecureStoreLike = {
  getItemAsync: (k) => SecureStore.getItemAsync(k),
  // iOS puts the others in an encrypted backup, which another phone can restore; Android backs up none.
  setItemAsync: (k, v) =>
    SecureStore.setItemAsync(k, v, staysHere(k) ? { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY } : {}),
  deleteItemAsync: (k) => SecureStore.deleteItemAsync(k),
};
