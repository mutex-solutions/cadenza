// Reading and answering on a narrow screen with a keyboard.
import { expect, test } from "../src/fixtures.ts";
import { makeCanvas } from "../src/canvas.ts";

test.use({ viewport: { width: 390, height: 900 } });

test("a long title fits and ordinary words stay whole", async ({ app, cadenza, page }) => {
  const title = "A".repeat(145);
  const id = await cadenza.seed.post("long-title", { session: "s1", title, template: "note", data: { body: "Hi" } });
  await page.goto(`/a/${id}`);
  const heading = page.getByRole("heading", { level: 1, name: title });
  await expect(heading).toBeVisible();
  expect.soft(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  await app.gotoLibrary();
  await expect(app.row(title).first()).toBeVisible();
  expect.soft(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  const canvas = await makeCanvas(cadenza.owner.client, `Checkout redesign payments ${title}`, "Hi");
  await page.goto(`/a/${canvas}`);
  expect(
    await page.getByRole("heading", { level: 1 }).evaluate((el) => {
      const range = document.createRange();
      const start = el.textContent.indexOf("payments");
      range.setStart(el.firstChild!, start);
      range.setEnd(el.firstChild!, start + "payments".length);
      return range.getClientRects().length;
    }),
  ).toBe(1);
  await app.moreMenu("Delete");
  const dialog = app.dialog(/Delete/);
  await expect(dialog).toBeVisible();
  expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
});

test("Undo keeps keyboard focus in view without moving mouse readers to the title", async ({ app, page }) => {
  await app.open("a1");
  await page.addStyleTag({ content: ".cz-ask.req { margin-top: 110vh }" });
  const allow = app.button("Only this session");
  const title = page.getByRole("heading", { level: 1 });
  await allow.click();
  await expect(app.toast(/can read it/)).toBeVisible();
  await app.undo();
  await expect(allow).toBeVisible();
  await expect(title).not.toBeInViewport();
  await allow.focus();
  await expect(allow).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(app.toast(/can read it/)).toBeVisible();
  await page.keyboard.press("Control+z");
  await expect(allow).toBeVisible();
  await expect(title).toBeFocused();
  await expect(title).toBeInViewport();
});
