// Pointing at a spot from a picture's comment button: by touch, with Escape, with the keyboard's place, on another part;
// and words begun on two parts in two tabs.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test, type World } from "./world.ts";

const picture = (page: Page, slot: string) => page.locator(`[data-slot="${slot}"] .cz-pick-area`).first();
const box = (page: Page) => page.getByRole("dialog").getByRole("textbox");

/** Opens the comments on the After picture, writes in them and begins to point. */
async function pointing(page: Page, { url, token, ids }: World) {
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(`${url}/a/${ids.a1}`);
  await page.locator('[data-slot="after"] > .cz-comment').click();
  await box(page).fill("This label");
  await page.getByRole("button", { name: "Point at a spot" }).click();
  await expect(page.locator(".cz-picking")).toHaveCount(1);
}

test.describe("on a phone's browser", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

  test("a tap on the picture opens the comment for that spot, and it stays open", async ({ page, world }) => {
    await pointing(page, world);
    const cancel = (await page.locator(".cz-pickbar button").boundingBox())!;
    expect.soft(cancel.height).toBeGreaterThanOrEqual(44);
    const at = picture(page, "after");
    await at.scrollIntoViewIfNeeded();
    const b = (await at.boundingBox())!;
    // The browser's click comes after the tap: count it, so that the check below is not too early.
    await page.evaluate(() => window.addEventListener("click", () => (document.body.dataset.clicked = "1"), true));
    await page.touchscreen.tap(b.x + b.width / 2, b.y + b.height - 12);
    await expect(page.locator("body")).toHaveAttribute("data-clicked", "1");
    await expect(box(page)).toHaveValue("This label");
    await expect(page.getByRole("dialog")).toContainText("On a spot in After");
  });
});

test("Escape while pointing goes back to the comment, not out of the artifact", async ({ page, world }) => {
  await pointing(page, world);
  const at = page.url();
  await page.keyboard.press("Escape");
  await expect(box(page)).toHaveValue("This label");
  expect(page.url()).toBe(at);
});

test("after pointing, closing the comments returns to the button they were opened with", async ({ page, world }) => {
  await pointing(page, world);
  await picture(page, "after").click();
  await expect(box(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.locator('[data-slot="after"] > .cz-comment')).toBeFocused();
});

test("the words come along when the spot is on another picture", async ({ page, world }) => {
  await pointing(page, world);
  await picture(page, "before").click();
  await expect(box(page)).toHaveValue("This label");
});

test("words begun on two parts in two tabs are both kept", async ({ page, world, context }) => {
  await context.addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  const open = async (tab: Page, part: number) => {
    await tab.goto(`${world.url}/a/${world.ids.a4}`);
    await tab.locator(".cz-slot > .cz-comment").nth(part).click();
    return box(tab);
  };
  const first = await open(page, 0);
  await first.fill("first");
  await (await open(await context.newPage(), 1)).fill("second");
  await first.fill("first, longer");
  const fresh = await context.newPage();
  await expect(await open(fresh, 1)).toHaveValue("second");
  await expect(await open(fresh, 0)).toHaveValue("first, longer");
});
