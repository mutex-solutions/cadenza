/** The session store's keychain (iOS) / keystore (Android) backend, over expo-secure-store. */
import * as SecureStore from "expo-secure-store";
import { orSay } from "@cadenza/app-transport";
import type { SecureStoreLike } from "../lib/session";
import { staysHere } from "../lib/storeKeys";

const FAILED = "Couldn't use this phone's secure storage. Restart Cadenza and try again.";

export const secureStore: SecureStoreLike = {
  getItemAsync: (k) => orSay(FAILED, () => SecureStore.getItemAsync(k)),
  // iOS puts the others in an encrypted backup, which another phone can restore; Android backs up none.
  setItemAsync: (k, v) =>
    orSay(FAILED, () =>
      SecureStore.setItemAsync(k, v, staysHere(k) ? { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY } : {}),
    ),
  deleteItemAsync: (k) => orSay(FAILED, () => SecureStore.deleteItemAsync(k)),
};
