// A row of the library eases in once and is then still: a movement that stays in effect costs work for every row at each
// step of a scroll, so a long list came to a stop.
import { expect } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test } from "./world.ts";

test.use({ reducedMotion: "no-preference" });

test("a row's movement ends once the row has eased in", async ({ page, world }) => {
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  await page.goto(world.url);
  const row = page.locator(".lib-list .lrow").first();
  await expect(row).toBeVisible();
  expect(await row.evaluate((el) => getComputedStyle(el).animationName)).toBe("lrow-in");
  const moving = () =>
    document.getAnimations().filter((a) => a.effect instanceof KeyframeEffect && a.effect.target?.classList.contains("lrow")).length;
  await expect.poll(() => page.evaluate(moving)).toBe(0);
});
