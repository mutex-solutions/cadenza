// A person aims before the settings arrive. A locator click would follow a moving button.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test } from "./world.ts";

test.use({ serviceWorkers: "block", viewport: { width: 390, height: 844 } });

async function hold(page: Page, path: string) {
  let release = () => {};
  const gate = new Promise<void>((resolve) => (release = resolve));
  const url = `**/api/v1/${path}`;
  await page.route(url, async (route) => {
    await gate;
    await route.continue();
  });
  return { requested: page.waitForRequest(url), release };
}

for (const size of [100, 200]) {
  test(`Add an email stays under the pointer when machines arrive at ${size}% text`, async ({ page, world }) => {
    await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
    const machines = await hold(page, "machines");
    const usage = await hold(page, "account/usage");
    await page.goto(world.url + "/settings/account");
    if (size === 200) await page.addStyleTag({ content: "html { font-size: 200% !important }" });
    await Promise.all([machines.requested, usage.requested]);
    const button = page.getByRole("button", { name: "Add an email" });
    const loading = page.locator(".set-hint.loading");
    await expect(loading).toBeVisible();
    expect(await loading.ariaSnapshot()).toContain("Loading…");
    await expect(button).toBeInViewport();
    await page.evaluate(() => document.fonts.ready);
    const before = (await button.boundingBox())!;
    const x = before.x + before.width / 2;
    const y = before.y + before.height / 2;
    await page.mouse.move(x, y);
    machines.release();
    await expect(loading).toBeHidden();
    await page.mouse.click(x, y);
    await expect(page.getByRole("form", { name: "Add an email" })).toBeVisible();
    usage.release();
  });
}
