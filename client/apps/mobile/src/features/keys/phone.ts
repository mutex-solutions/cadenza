/** What a card about a key asks of the phone itself. */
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
}

/**
 * The installed app has no native part for either, and an update over the air can't bring one: until a build of the app
 * has them, neither works and no card opens its field.
 */
export const phoneWithoutParts: KeyPhone = {
  unlock: async () => "unavailable",
  hideScreen: async () => undefined,
};
