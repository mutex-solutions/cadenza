// Late account readings must not move the controls a person is about to press.
import { expect } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test } from "./world.ts";

test.use({ serviceWorkers: "block", viewport: { width: 390, height: 844 } });

for (const settings of [true, false]) {
  const control = settings ? "Add an email" : "Filter";
  test(`${control} stays put when usage arrives at double text size`, async ({ page, world }) => {
    await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    const usage = "**/api/v1/account/usage";
    const requested = page.waitForRequest(usage);
    await page.route(usage, async (route) => {
      await held;
      await route.fulfill({ json: { artifacts: 8532, max_artifacts: 10000, bytes: 179720, max_bytes: 2 ** 31, machines: 1 } });
    });
    await page.goto(world.url + (settings ? "/settings/account" : "/"));
    await page.addStyleTag({ content: "html { font-size: 200% !important }" });
    const button = page.getByRole("button", { name: control, exact: true });
    await expect(button).toBeVisible();
    // Usage loads after the first library rows. Measure with the filter counts already in place.
    await requested;
    await page.evaluate(() => document.fonts.ready);
    const before = await button.boundingBox();
    release();
    await expect(page.getByText(/85%/)).toBeVisible();
    expect(await button.boundingBox()).toEqual(before);
    if (!settings) {
      const link = page.locator("main a[href='/settings/account']");
      expect(await link.evaluate((a) => a.getClientRects().length)).toBe(1);
      await page.addStyleTag({ content: "html { font-size: 100% !important }" });
      // The new text size draws the filters again, and the first focus can land on the button that goes.
      await expect(async () => {
        await button.focus();
        await page.keyboard.press("Tab");
        await expect(link).toBeFocused({ timeout: 500 });
      }).toPass({ timeout: 5_000 });
      const filterBottom = await button.evaluate((b) => b.getBoundingClientRect().bottom);
      const ring = await link.evaluate((a) => {
        const box = a.getBoundingClientRect();
        const style = getComputedStyle(a);
        return { height: box.height, top: box.top - parseFloat(style.outlineWidth) - parseFloat(style.outlineOffset) };
      });
      expect(ring.height).toBeGreaterThanOrEqual(44);
      expect(ring.top).toBeGreaterThan(filterBottom + 1);
    }
  });
}

for (const path of ["/settings/account", "/admin/server"]) {
  test(`${path} leaves room for limits at tablet width with large text`, async ({ page, world }) => {
    await page.setViewportSize({ width: 768, height: 1024 });
    await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
    await page.goto(world.url + path);
    const rail = page.locator(".set-side");
    await expect(rail).toBeVisible();
    const zoom = await page.addStyleTag({ content: "html { font-size: 200% !important }" });
    const pane = page.locator(".set-pane");
    await expect.poll(() => pane.evaluate((p) => p.clientWidth)).toBeGreaterThan(390);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(768);
    await zoom.evaluate((s) => s.parentNode?.removeChild(s));
    await expect(rail).toBeVisible();
  });
}
