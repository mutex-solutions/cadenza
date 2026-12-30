/** What a card with a field asks of the phone itself, as far as this build of the app can do it. Nothing here is promised to the person. */
import { screenPart, unlockPart } from "../../native/keyGuards";

export interface KeyPhone {
  /**
   * Asks the person to unlock the phone again, before a card shows its fields. "unavailable": this build has no part
   * for it, or the phone has no lock, so there is nothing to ask. Anything but a yes of a part that is there is "cancelled".
   */
  unlock(reason: string): Promise<"unlocked" | "cancelled" | "unavailable">;
  /** Keeps the screen out of screenshots and recordings until the function it gives back is called. Undefined: not in this build. */
  hideScreen(): Promise<(() => void) | undefined>;
}

/** What the part says of a phone that has no lock at all. */
const NO_LOCK = ["not_enrolled", "passcode_not_set", "not_available"];

/** How many cards hide the screen now: the last one shows it again. */
let hiding = 0;

export const thisPhone: KeyPhone = {
  async unlock(reason) {
    const part = unlockPart();
    if (!part?.authenticateAsync) return "unavailable";
    try {
      const { success, error } = await part.authenticateAsync({ promptMessage: reason, cancelLabel: "Cancel" });
      if (success) return "unlocked";
      return NO_LOCK.includes(error ?? "") ? "unavailable" : "cancelled";
    } catch {
      // A lock that is there and fails opens nothing.
      return "cancelled";
    }
  },
  async hideScreen() {
    const part = screenPart();
    if (!part?.preventScreenCapture) return undefined;
    hiding += 1;
    let held = true;
    const release = () => {
      if (!held) return;
      held = false;
      hiding -= 1;
      if (hiding === 0) void part.allowScreenCapture?.().catch(() => undefined);
    };
    try {
      await part.preventScreenCapture();
      return release;
    } catch {
      release();
      return undefined;
    }
  },
};
