// JavaScript side of the cadenza-keyboard native module. On devices without the module (tests, iOS, an older build of
// the app) it does nothing, and the keyboard comes up with the first tap.
import { requireOptionalNativeModule } from "expo";

const native = requireOptionalNativeModule<{ show(): Promise<void> }>("CadenzaKeyboard");

/** Brings the keyboard up for the web page that has the caret: Android only does so by itself after a tap in it. */
export function showKeyboard(): void {
  void native?.show().catch(() => undefined);
}
