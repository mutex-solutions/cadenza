// The home sign-in choice arrives separately from the rest of Server settings.
import { emptyTest as test, expect } from "../src/fixtures.ts";

const name = "Password on the home network";

test("a late Security group leaves Export in place and keeps confirmation actions together", async ({ page }) => {
  let ready = () => {};
  const held = new Promise<void>((done) => (ready = done));
  await page.route("**/api/v1/auth/settings", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto("/settings/server");
  const link = page.getByRole("link", { name: "Export everything" });
  await expect(link).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  const before = await link.boundingBox();
  ready();
  const toggle = page.getByRole("switch", { name });
  await expect(toggle).toBeEnabled();
  expect(await link.boundingBox()).toEqual(before);
  await toggle.click();
  const turn = page.getByRole("button", { name: "Turn on" });
  const cancel = page.getByRole("button", { name: "Cancel" });
  const top = (await turn.boundingBox())!.y;
  expect(top).toBe((await cancel.boundingBox())!.y);

  await page.getByLabel("Current password").fill("wrong password");
  await turn.click();
  await expect(page.getByRole("alert")).toContainText(/wrong password/i);
  await expect(turn).toBeInViewport({ ratio: 1 });
  await expect(cancel).toBeInViewport({ ratio: 1 });
  expect(Math.abs((await turn.boundingBox())!.y - top)).toBeLessThanOrEqual(1);
});

test("at double text on a phone the switch clears its label and confirmation stays in view", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/settings/server");
  await page.addStyleTag({ content: "html { font-size: 200% !important }" });
  const toggle = page.getByRole("switch", { name });
  await expect(toggle).toBeEnabled();
  await page.evaluate(() => document.fonts.ready);
  const label = await page.getByText(name, { exact: true }).boundingBox();
  expect((await toggle.boundingBox())!.y).toBeGreaterThanOrEqual(label!.y + label!.height);
  await toggle.click();
  const field = page.getByLabel("Current password");
  await expect(field).toBeVisible();
  await expect(field).toBeFocused();
  await expect(field).toBeInViewport({ ratio: 1 });
  await expect(page.getByText(/Without HTTPS/)).toBeInViewport({ ratio: 1 });
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(toggle).toBeFocused();
  await expect(toggle).toBeInViewport({ ratio: 1 });
  await expect(page.getByText(name, { exact: true })).toBeInViewport({ ratio: 1 });
});

test("the settings rail leaves room for the home password form at tablet width with double text", async ({ page }) => {
  await page.setViewportSize({ width: 768, height: 1024 });
  await page.goto("/settings/server");
  await page.addStyleTag({ content: "html { font-size: 200% !important }" });
  const toggle = page.getByRole("switch", { name });
  await expect(toggle).toBeEnabled();
  await page.evaluate(() => document.fonts.ready);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(768);
  await toggle.click();
  const security = page.getByRole("region", { name: "Security" });
  const right = await security.evaluate((el) => el.getBoundingClientRect().right);
  for (const control of [toggle, page.getByLabel("Current password"), page.getByRole("button", { name: "Cancel" })]) {
    expect(await control.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThanOrEqual(right);
  }
});
