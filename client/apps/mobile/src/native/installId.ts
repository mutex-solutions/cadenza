/**
 * This install's id for one server, made once and kept on the phone: asking a server to connect again replaces the
 * request this phone made before, instead of leaving both to approve.
 */
import * as Crypto from "expo-crypto";
import { newInstallId } from "@cadenza/app-state";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

const KEY = STORE_KEYS.install;

export async function installIdFor(serverUrl: string): Promise<string> {
  let seed = await secureStore.getItemAsync(KEY).catch(() => null);
  if (!seed) {
    seed = newInstallId((n) => Crypto.getRandomBytes(n));
    await secureStore.setItemAsync(KEY, seed).catch(() => undefined);
  }
  // A different id for each server, so two servers can't tell they see the same phone.
  return Crypto.digestStringAsync(Crypto.CryptoDigestAlgorithm.SHA256, `${seed}\n${serverUrl}`);
}
