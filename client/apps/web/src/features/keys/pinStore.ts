/** Where a browser keeps what it remembers of the computers whose words were compared: for every tab, until it is cleared. */
import { orSay } from "@cadenza/app-transport";
import type { PinStore } from "@cadenza/key-card";

const UNREAD = "This browser doesn't let Cadenza read what it keeps. Allow this site to keep data, then try again.";
const UNKEPT = "This browser couldn't keep this. Make room or allow this site to keep data, then try again.";

/** A browser that keeps nothing says so: a pin that is only thought to be kept would hide a changed helper. */
export const browserPins: PinStore = {
  get: (key) => orSay(UNREAD, () => localStorage.getItem(key) ?? undefined),
  set: (key, value) => orSay(UNKEPT, () => localStorage.setItem(key, value)),
  remove: (key) => orSay(UNKEPT, () => localStorage.removeItem(key)),
};
