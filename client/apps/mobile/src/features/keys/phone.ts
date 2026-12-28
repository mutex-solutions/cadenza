/** What a card about a key asks of the phone itself. */
import { keyChecks, type KeyCrypto } from "@cadenza/key-card";

export interface KeyPhone {
  /**
   * Asks the person to unlock the phone again, before a card shows its field. Only "unlocked" opens it. "unavailable":
   * this app or this phone can't ask.
   */
  unlock(reason: string): Promise<"unlocked" | "cancelled" | "unavailable">;
  /**
   * Keeps the screen out of screenshots and recordings until the function it gives back is called. Undefined: this app
   * or this phone can't, so no key may be typed.
   */
  hideScreen(): Promise<(() => void) | undefined>;
  /** False: this app has no part for either, so its screens say from the start that a key is sent elsewhere. */
  takesKeys?: false;
}

/**
 * The installed app has no native part for either, and an update over the air can't bring one: until a build of the app
 * has them, neither works and no card opens its field.
 */
export const phoneWithoutParts: KeyPhone = {
  unlock: async () => "unavailable",
  hideScreen: async () => undefined,
  takesKeys: false,
};

/**
 * Checks what a computer's helper signed, and seals nothing: no card opens its field here (above), so the library for it
 * would only make the app larger. It comes with those parts: keyCrypto of @cadenza/key-card/seal then takes this one's place.
 */
export const cryptoWithoutParts: KeyCrypto = {
  ...keyChecks,
  sealAnswer: () => Promise.reject(new Error("this phone seals no key")),
};
