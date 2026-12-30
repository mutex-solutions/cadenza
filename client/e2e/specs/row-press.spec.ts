// A row is pressed, and the search's answer comes before the release: the click still opens that row. How a browser
// makes a click of a press and a release depends on its engine, so this runs in all three.
import type { Page } from "@playwright/test";
import { expect, test } from "../src/fixtures.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

async function holdSearch(page: Page, title: string) {
  let answer = () => {};
  const held = new Promise<void>((go) => (answer = go));
  await page.route(
    (url) => url.pathname.endsWith("/api/v1/library") && url.searchParams.get("q") === title,
    async (route) => {
      await held;
      await route.continue();
    },
  );
  return answer;
}

for (const group of ["Client", "Date"])
  for (const outside of [false, true])
    test(`a row ${outside ? "survives a release outside" : "opens"} when search answers during the press, grouped by ${group.toLowerCase()}`, async ({
      app,
      page,
    }) => {
      const answer = await holdSearch(page, "redesign");
      await app.gotoLibrary();
      const row = app.row(/Checkout redesign/).first();
      await expect(row).toBeVisible();
      await page.getByRole("button", { name: /^Group by/ }).click();
      await page.getByRole("menuitemradio", { name: new RegExp(`^${group}`) }).click();
      await expect(row).toBeVisible();
      await page.getByRole("searchbox", { name: "Find an artifact" }).fill("redesign");
      await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => null))).then(() => true));
      await row.scrollIntoViewIfNeeded();
      await expect(app.row(/Checkout tests/).first()).toBeAttached();
      await expect(row).toHaveAttribute("data-row", app.id("a1"));
      const pressed = (await row.elementHandle())!;
      const box = (await row.boundingBox())!;
      await page.mouse.move(box.x + 60, box.y + box.height / 2);
      await page.mouse.down();
      answer();
      await expect(page.getByRole("status").filter({ hasText: "match “redesign”" })).toBeVisible();
      expect.soft(await pressed.evaluate((el) => el.isConnected)).toBe(true);
      if (outside) await page.mouse.move(1, 1);
      await page.mouse.up();
      if (outside) {
        await expect(app.row(/Checkout tests/)).toHaveCount(0);
        await expect(row).toHaveAttribute("data-row", app.id("a1"));
        expect(await row.evaluate((el, old) => el === old, pressed)).toBe(true);
        await expect(page).not.toHaveURL(/\/a\//);
        return;
      }
      await expect(page).toHaveURL(new RegExp(`/a/${app.id("a1")}`));
    });

for (const late of [false, true])
  test(`a wrapped search count ${late ? "whose words load late " : ""}does not move the pressed sidebar link`, async ({ app, page }) => {
    const title = "Move orders queries to sqlc";
    const answer = await holdSearch(page, title);
    let load = () => {};
    const loaded = new Promise<void>((go) => (load = go));
    let asked = false;
    if (late)
      await page.route(/\/late-[^/]*\.js$/, async (route) => {
        asked = true;
        await loaded;
        await route.continue();
      });
    await app.open("a1");
    const side = page.locator(".sidebar");
    const count = side.locator(".lt-sub");
    const row = app.row(title, side);
    await expect(row).toHaveAttribute("data-row", app.id("a6"));
    await side.getByRole("searchbox").fill(title);
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => null))).then(() => true));
    await row.scrollIntoViewIfNeeded();
    if (late) {
      await expect.poll(() => asked).toBe(true);
      await expect(count).toBeEmpty();
    }
    const box = (await row.boundingBox())!;
    await page.mouse.move(box.x + 55, box.y + 8);
    await page.mouse.down();
    answer();
    load();
    await expect(count).toContainText(`match “${title}”`);
    expect.soft((await row.boundingBox())!.y).toBe(box.y);
    await page.mouse.up();
    await expect(page).toHaveURL(new RegExp(`/a/${app.id("a6")}`));
    await expect(count).toBeVisible();
  });
