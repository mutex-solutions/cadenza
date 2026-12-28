/** Where the phone keeps what it remembers of the computers whose words were compared: its secure store. */
import type { PinStore } from "@cadenza/key-card";
import type { SecureStoreLike } from "../../lib/session";
import { keyPinNames, STORE_KEYS } from "../../lib/storeKeys";
import { secureStore } from "../../native/secureStore";

/** @internal Exported for its tests. */
export function pinsIn(store: SecureStoreLike): PinStore {
  let last: Promise<unknown> = Promise.resolve();
  return {
    get: async (key) => (await store.getItemAsync(key)) ?? undefined,
    // One at a time, for all pins share the list of their names. The name comes first: iOS keeps both when the app is
    // deleted, and a new install forgets only what the list has.
    set: (key, value) => {
      const write = async () => {
        const names = keyPinNames(await store.getItemAsync(STORE_KEYS.keyPins));
        if (!names.includes(key)) await store.setItemAsync(STORE_KEYS.keyPins, JSON.stringify([...names, key]));
        await store.setItemAsync(key, value);
      };
      const turn = last.then(write, write);
      last = turn;
      return turn;
    },
    remove: (key) => store.deleteItemAsync(key),
  };
}

export const phonePins: PinStore = pinsIn(secureStore);
