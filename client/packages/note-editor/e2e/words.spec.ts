// Words that arrive in one finished piece, as some input methods send them. Playwright's insertText does so in Firefox.
import { expect, test } from "@playwright/test";
import { focus, load, open, select, text } from "./pages.ts";

test("Undo takes back one finished word at a time, and Redo brings each back", async ({ page }) => {
  await page.clock.install();
  await open(page);
  await load(page, "Milk.");
  await focus(page);
  await select(page, 5);
  const steps = ["Milk.", "Milk. one", "Milk. one two", "Milk. one two three"];
  for (const word of [" one", " two", " three"]) {
    const before = await text(page);
    await page.keyboard.insertText(word);
    await expect.poll(() => text(page)).toBe(before + word);
    // Words written one right after the other are one step.
    await page.clock.fastForward(2000);
  }
  for (const step of steps.slice(0, -1).reverse()) {
    await page.evaluate(() => window.noteTest!.undo());
    expect(await text(page)).toBe(step);
  }
  for (const step of steps.slice(1)) {
    await page.evaluate(() => window.noteTest!.redo());
    expect(await text(page)).toBe(step);
  }
});
