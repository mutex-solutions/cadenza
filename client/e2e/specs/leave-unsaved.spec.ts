// Words that neither the server nor this browser has: the page stays open until the person chose, however it is left.
import type { Page } from "@playwright/test";
import { canvasBody, canvasText, makeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

test.describe.configure({ timeout: 60_000 });
test.use({ viewport: { width: 390, height: 844 } });

const BODY = "Gặp nhau ở ga lúc 8 giờ.";
const MORE = " Đổi giờ hẹn sang 9 giờ.";
const button = (page: Page, name: string | RegExp) => page.getByRole("button", { name, exact: true });
const question = (page: Page) => page.getByRole("dialog", { name: "Your changes aren't saved" });

/** Fills this address's storage to its last byte. */
const fill = (page: Page) =>
  page.evaluate(() => {
    for (let size = 1 << 20, n = 0; size >= 1; size = Math.floor(size / 2))
      for (;;)
        try {
          localStorage.setItem(`filler-${n++}`, "x".repeat(size));
        } catch {
          break;
        }
  });

for (const full of [true, false])
  test(`a note left offline with ${full ? "no room" : "room"} in this browser keeps its last words`, async ({ page, context, cadenza }) => {
    const { client } = cadenza.owner;
    const id = await makeCanvas(client, "Lịch trình", BODY);
    await page.goto("/");
    await page.goto(`/a/${id}`);
    await button(page, "Edit").click();
    await canvasText(page).click();
    await page.keyboard.press("ControlOrMeta+End");
    if (full) await fill(page);
    await context.setOffline(true);
    await page.keyboard.insertText(MORE);
    await expect(button(page, "Not saved. Try again")).toBeVisible();

    if (full) {
      // The app's Back, and the browser's.
      for (const go of [() => button(page, /Back/).click(), () => page.evaluate(() => history.back())]) {
        await go();
        await expect(question(page)).toBeVisible();
        await question(page).getByRole("button", { name: "Close" }).click();
        await expect(canvasText(page)).toContainText(MORE.trim());
        expect(new URL(page.url()).pathname).toBe(`/a/${id}/edit`);
      }
      await button(page, /Back/).click();
      await button(page, "Try again").click();
      await expect(page.getByText("Still not saved.")).toBeVisible();
      await context.setOffline(false);
      await button(page, "Try again").click();
    } else {
      await button(page, /Back/).click();
      await expect(question(page)).toHaveCount(0);
      await expect(canvasText(page)).toBeHidden();
      await context.setOffline(false);
    }
    await expect(canvasText(page)).toBeHidden();
    await expect.poll(() => canvasBody(client, id), { timeout: 20_000 }).toBe(BODY + MORE);
  });
