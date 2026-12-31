// Where focus goes when a menu of the library closes: to the row a key opened it from, else to its own button.
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";
import type { App } from "../src/app.ts";

const focused = (page: Page) => page.locator(":focus");

/** Waits for the rows and the keys, then goes to the first row with j. */
async function toRow(app: App, page: Page): Promise<string> {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Filter", exact: true })).toBeEnabled();
  await expect(async () => {
    await page.keyboard.press("j");
    await expect(focused(page)).toHaveAttribute("data-row", /./, { timeout: 500 });
  }).toPass();
  return (await focused(page).getAttribute("data-row"))!;
}

async function closed(app: App, page: Page) {
  await expect(app.menu).toBeVisible();
  await expect(app.menu.locator(":focus").or(app.menu.and(focused(page)))).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(app.menu).toBeHidden();
}

for (const key of ["f", "."]) {
  test(`${key} from a row: esc gives the row focus back, and o opens it`, async ({ app, page }) => {
    const id = await toRow(app, page);
    const label = (await focused(page).getAttribute("aria-label"))!;
    await page.keyboard.press(key);
    await closed(app, page);
    await expect(focused(page)).toHaveAttribute("data-row", id);
    // What a screen reader is on.
    await expect(page.getByRole("link", { name: label, exact: true }).and(focused(page))).toHaveCount(1);
    await page.keyboard.press("o");
    await expect.poll(() => new URL(page.url()).pathname).toBe(`/a/${id}`);
  });
}

test("the row has focus back also after a choice in the filters that it is still under", async ({ app, page }) => {
  const id = await toRow(app, page);
  await page.keyboard.press("f");
  const agents = app.menu.getByRole("menuitemradio", { name: "From agents", exact: true });
  await agents.focus();
  await page.keyboard.press("Enter");
  await expect(agents).toBeChecked();
  await expect(page.locator(".lib-list")).toHaveAttribute("aria-busy", "false");
  await closed(app, page);
  await expect(focused(page)).toHaveAttribute("data-row", id);
});

test("a menu opened with the mouse, or from its own button, gives the button focus back", async ({ app, page }) => {
  const id = await toRow(app, page);
  const filter = page.getByRole("button", { name: "Filter", exact: true });
  await filter.click();
  await closed(app, page);
  await expect(filter).toBeFocused();
  await page.keyboard.press("Enter");
  await closed(app, page);
  await expect(filter).toBeFocused();
  const item = page.locator("li", { has: page.locator(`[data-row="${id}"]`) });
  await item.locator("[data-row]").focus();
  await item.hover();
  await item.locator(".row-more").click();
  await closed(app, page);
  await expect(item.locator(".row-more")).toBeFocused();
});
