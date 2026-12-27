import type { BrowserContext, Page } from "@playwright/test";

/**
 * Lets a test read and write the clipboard. Only Chromium has this permission to give; Firefox takes a setting instead
 * (playwright.config.ts).
 */
export async function allowClipboard(context: BrowserContext): Promise<void> {
  if (context.browser()?.browserType().name() === "chromium") await context.grantPermissions(["clipboard-read", "clipboard-write"]);
}

/**
 * Copies something and pastes it with the keys, where the focus is. A paste event made by hand won't do: Firefox leaves
 * out what it carries.
 */
export async function pasteItem(page: Page, type: "text/html" | "image/png", base64: string): Promise<void> {
  await allowClipboard(page.context());
  await page.evaluate(
    async ([t, b]) => {
      const bytes = Uint8Array.from(atob(b!), (c) => c.charCodeAt(0));
      await navigator.clipboard.write([new ClipboardItem({ [t!]: new Blob([bytes], { type: t }) })]);
    },
    [type, base64],
  );
  await page.keyboard.press("ControlOrMeta+v");
}
