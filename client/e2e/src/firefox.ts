import type { BrowserContext } from "@playwright/test";

/**
 * Firefox 159 crashes when ariaLabelledByElements is read in a page from two script worlds: Playwright's own, for a
 * lookup by role, and then the page's, for a check with axe or evaluateAll. Cadenza never reads it, so in the page it
 * is taken away.
 */
export async function keepFromCrashing(context: BrowserContext): Promise<void> {
  if (context.browser()?.browserType().name() !== "firefox") return;
  await context.addInitScript(() => void Reflect.deleteProperty(Element.prototype, "ariaLabelledByElements"));
}
