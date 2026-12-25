import { currentLook } from "./look.ts";
import { loadStyleFonts } from "./styleFonts.ts";

/**
 * Starts loading the font of long text, so it is there before an artifact's text is; without this the browser asks
 * for it only once that text is laid out. A failure leaves the stand-in, as for any font.
 */
export async function loadReadingFont(): Promise<void> {
  // Until the style's stylesheet is there, the browser doesn't know its fonts and would load nothing.
  await loadStyleFonts(currentLook().style);
  const family = getComputedStyle(document.documentElement).getPropertyValue("--prose").trim();
  if (family) await document.fonts?.load(`1em ${family}`).catch(() => undefined);
}
