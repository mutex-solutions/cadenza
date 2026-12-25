import type { Locator, Page } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

// The second click of a double click lands on what the first one opened.

/** A double click whose second half comes once `opened` is there. */
async function doubleClick(page: Page, button: Locator, opened: Locator) {
  // A button that stands in while its menu loads is off, and hover doesn't wait for that.
  await expect(button).toBeEnabled();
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
    // On a phone-size screen the menu is a sheet over the lower half: beside it is above it.
    await page.mouse.click(5, width === 390 ? 5 : 500);
    await expect(menu).toHaveCount(0);
  });

for (const width of [390, 1440])
  test(`a double click on Theme picks no theme: ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.goto("/");
    await page.getByRole("button", { name: "More", exact: true }).first().click();
    const choices = page.getByRole("menuitemradio");
    const look = () => page.evaluate(() => localStorage.getItem("cadenza.look"));
    const before = await look();
    await doubleClick(page, page.getByRole("menuitem", { name: /^Theme/ }), choices.first());
    const checked = () => choices.evaluateAll((all) => all.filter((x) => x.ariaChecked === "true").map((x) => x.textContent));
    const picked = await checked();
    expect(await look()).toBe(before);
    await choices.and(page.locator('[aria-checked="false"]')).first().click();
    await expect.poll(checked).not.toEqual(picked);
  });

test("a double click on Remove link asks, and only a new click removes it", async ({ app, page, cadenza }) => {
  // In this window the answer comes where the button was.
  await page.setViewportSize({ width: 600, height: 1280 });
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Public copy rules", "# Public copy rules");
  await client.call("copy-publish", { params: { id }, body: { host_id: cadenza.seed.host!.id } });
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  const removed: string[] = [];
  page.on("request", (r) => r.method() === "DELETE" && removed.push(new URL(r.url()).pathname));
  const dialog = app.dialog(/^Share/);
  const button = dialog.getByRole("button", { name: "Remove link" });
  const { width, height } = (await button.boundingBox())!;
  await button.click({ position: { x: width * 0.3, y: height * 0.88 } });
  const answer = dialog.getByRole("group", { name: "Remove link" }).getByRole("button", { name: "Remove link" });
  await expect(answer).toBeVisible();
  const under = () => answer.evaluate((el) => el.matches(":hover"));
  expect(await under(), "the answer is under the pointer").toBe(true);
  await page.mouse.down({ clickCount: 2 });
  await page.mouse.up({ clickCount: 2 });
  await expect(answer).toBeEnabled();
  expect(removed).toEqual([]);
  await answer.click();
  await expect(dialog.getByRole("button", { name: "Create link on Mutex share" })).toBeVisible();
  expect(removed).toHaveLength(1);
});
