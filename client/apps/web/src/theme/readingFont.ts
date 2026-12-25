/**
 * Starts loading the font of long text, so it is there before an artifact's text is; without this the browser asks
 * for it only once that text is laid out. A failure leaves the stand-in, as for any font.
 */
export function loadReadingFont(): void {
  const family = getComputedStyle(document.documentElement).getPropertyValue("--prose").trim();
  if (family) document.fonts?.load(`1em ${family}`).catch(() => undefined);
}
