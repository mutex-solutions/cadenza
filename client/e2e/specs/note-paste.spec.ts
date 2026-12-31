// What other programs put on the clipboard, pasted into a note with the keys. Runs in Chromium, Firefox and WebKit.
import type { Page } from "@playwright/test";
import { canvasTexts, writeCanvas } from "../src/canvas.ts";
import { pasteItems } from "../src/clipboard.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

test.use({ serviceWorkers: "block" });

const undo = (page: Page) => page.getByRole("button", { name: "Undo", exact: true }).click();

/** Opens a note with one line under its title, the caret at its end. */
async function start(page: Page): Promise<void> {
  await page.goto("/new");
  await writeCanvas(page, "Pasted\nab");
}

for (const [name, given] of [
  ["Windows", "one\r\n\r\ntwo"],
  ["old Mac", "one\r\rtwo"],
] as const) {
  test(`${name} line ends become lines, blank ones too, and one undo takes them back`, async ({ page, cadenza }) => {
    await start(page);
    await pasteItems(page, { "text/plain": given });
    const texts = () => canvasTexts(cadenza.owner.client);
    await expect.poll(texts).toEqual(["abone\n\ntwo\n"]);
    const heights = await page.locator(".cm-line").evaluateAll((all) => all.map((l) => l.getBoundingClientRect().height));
    expect(Math.min(...heights)).toBeGreaterThan(10);
    await undo(page);
    await expect.poll(texts).toEqual(["ab\n"]);
  });
}
