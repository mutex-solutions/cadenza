// JavaScript side of the cadenza-buttonbar native module. On devices without the module (tests, iOS, an older build of
// the app) it does nothing, and the bar keeps the look it had when the app started.
import { requireOptionalNativeModule } from "expo";

const native = requireOptionalNativeModule<{ setLook(look: "light" | "dark"): Promise<void> }>("CadenzaButtonBar");

/** Gives the bar with Back, Home and Recents the look of the app: Android sets it only once, when the window is made. */
export function setButtonBar(look: "light" | "dark"): void {
  void native?.setLook(look).catch(() => undefined);
}
