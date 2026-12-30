/** The session store's keychain (iOS) / keystore (Android) backend, over expo-secure-store. */
import * as SecureStore from "expo-secure-store";
import { orSay } from "@cadenza/app-transport";
import type { SecureStoreLike } from "../lib/session";
import { staysHere, WORDS_KEYS } from "../lib/storeKeys";
import { giveReserveBack, makeReserve, outOfSpace } from "./reserve";

const FAILED = "Couldn't use this phone's secure storage. Restart Cadenza and try again.";

/** Whether it holds what a person wrote and didn't send. */
const isWords = (k: string) => WORDS_KEYS.some((key) => k.startsWith(key("")));

// iOS puts the others in an encrypted backup, which another phone can restore; Android backs up none.
const set = (k: string, v: string) =>
  SecureStore.setItemAsync(k, v, staysHere(k) ? { keychainAccessible: SecureStore.WHEN_UNLOCKED_THIS_DEVICE_ONLY } : {});

/**
 * Android gives no error when a value didn't reach the disk, and reads it back until the app closes. A delete does: it
 * writes what the disk is behind with, and fails when it can't. No value has this name.
 */
async function setOnDisk(k: string, v: string): Promise<void> {
  await set(k, v);
  await SecureStore.deleteItemAsync(`none.${k}`);
}

/** On a full phone the reserve makes room for them. */
async function setWords(k: string, v: string): Promise<void> {
  try {
    await setOnDisk(k, v);
  } catch (e) {
    if (!outOfSpace(e)) throw e;
    giveReserveBack();
    await setOnDisk(k, v);
  }
  makeReserve();
}

export const secureStore: SecureStoreLike = {
  getItemAsync: (k) =>
    orSay(FAILED, () => {
      // Words are read as the app starts: the reserve is there before the first ones are written.
      if (isWords(k)) makeReserve();
      return SecureStore.getItemAsync(k);
    }),
  setItemAsync: (k, v) => orSay(FAILED, () => (isWords(k) ? setWords(k, v) : set(k, v))),
  deleteItemAsync: (k) => orSay(FAILED, () => SecureStore.deleteItemAsync(k)),
};
