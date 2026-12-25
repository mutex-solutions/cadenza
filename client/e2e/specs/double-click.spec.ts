import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";

// The second click of a double click lands on what the first one opened.

/** A double click whose second half comes once `opened` is there. */
async function doubleClick(page: Page, button: Locator, opened: Locator) {
  await button.hover();
  await page.mouse.down({ clickCount: 1 });
  await page.mouse.up({ clickCount: 1 });
  await expect(opened).toBeVisible();
  await page.mouse.down({ clickCount: 2 });
  await page.mouse.up({ clickCount: 2 });
}

for (const width of [390, 1440])
  test(`a dialog and a menu stay open after a double click, and a click beside them closes them: ${width}`, async ({ app, page }) => {
    await page.setViewportSize({ width, height: 844 });
    await app.open("a1");
    const share = app.dialog(/^Share/);
    const menu = page.getByRole("menu", { name: "More" });
    await doubleClick(page, app.more, menu);
    await expect(menu).toBeVisible();
    await doubleClick(page, menu.getByRole("menuitem", { name: /^Share/ }), share);
    await expect(share).toBeVisible();
    await page.mouse.click(5, 5);
    await expect(share).toHaveCount(0);

    await page.goto("/");
    await doubleClick(page, page.getByRole("button", { name: "More", exact: true }).first(), menu);
    await expect(menu).toBeVisible();
    await page.mouse.click(5, 500);
    await expect(menu).toHaveCount(0);
  });
