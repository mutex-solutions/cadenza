import { expect, type BrowserContext, type Page } from "@playwright/test";

/**
 * Lets a test read and write the clipboard. Only Chromium has this permission to give; Firefox takes a setting instead
 * (playwright.config.ts).
 */
export async function allowClipboard(context: BrowserContext): Promise<void> {
  if (context.browser()?.browserType().name() === "chromium") await context.grantPermissions(["clipboard-read", "clipboard-write"]);
}

/** The text that was copied, pasted with the keys into a page of its own: WebKit lets no script read the clipboard. */
export async function copiedText(page: Page): Promise<string> {
  const other = await page.context().newPage();
  await other.setContent("<textarea></textarea>");
  const field = other.locator("textarea");
  await field.press("ControlOrMeta+v");
  await expect(field).not.toHaveValue("");
  const text = await field.inputValue();
  await other.close();
  return text;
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

/** Copies words in one or more forms, as another program does, and pastes them with the keys where the focus is. */
export async function pasteItems(page: Page, items: Record<string, string>): Promise<void> {
  await allowClipboard(page.context());
  await page.evaluate(
    (all) =>
      navigator.clipboard.write([
        new ClipboardItem(Object.fromEntries(Object.entries(all).map(([t, v]) => [t, new Blob([v], { type: t })]))),
      ]),
    items,
  );
  await page.keyboard.press("ControlOrMeta+v");
}

/** Copies all of another page with the keys. The page it is for has the focus again afterwards. */
export async function copyFrom(page: Page, html: string): Promise<void> {
  const other = await page.context().newPage();
  await other.setContent(html);
  await other.keyboard.press("ControlOrMeta+a");
  await other.keyboard.press("ControlOrMeta+c");
  await other.close();
  await page.bringToFront();
}
