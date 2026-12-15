import { expect, guideCase } from "../src/fixtures.ts";

// Test guide group "Keyboard and screen readers" (design/test-guide.html).

guideCase("kb-tab", "Tab through the app", ["library"], async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: /Skip/ })).toBeFocused();
  // Following the skip link passes the header: search is the next stop.
  await page.keyboard.press("Enter");
  await page.keyboard.press("Tab");
  await expect(app.search).toBeFocused();
  const stops: string[] = [];
  for (let i = 0; i < 6; i++) {
    await page.keyboard.press("Tab");
    stops.push(await page.evaluate(() => document.activeElement?.getAttribute("role") ?? document.activeElement?.tagName ?? ""));
    const ring = await page.evaluate(() => getComputedStyle(document.activeElement!).outlineStyle);
    expect(ring).not.toBe("none");
  }
  expect(stops.filter((r) => r === "A" || r === "link").length).toBeLessThanOrEqual(2);
});

guideCase("kb-keys", "Every key", ["artifact", "keyboard"], async ({ app, page }) => {
  await app.open("a3");
  await page.keyboard.press("?");
  const keys = app.dialog(/Keyboard/);
  await expect(keys).toBeVisible();
  await expect(keys).toContainText("ctrl K");
  await page.keyboard.press("Escape");
  await page.keyboard.press("j");
  await expect(page.locator(":focus")).toHaveCount(1);
  await page.keyboard.press("k");
  await expect(page.locator(":focus")).toHaveCount(1);
});

guideCase("kb-scroll", "Scroll by keyboard", ["artifact", "library"], async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await app.open("a7");
  const scrolled = () =>
    page.evaluate(() => (document.scrollingElement?.scrollTop ?? 0) + (document.querySelector("main")?.scrollTop ?? 0));
  await page.keyboard.press("Space");
  await expect.poll(scrolled).toBeGreaterThan(0);
  await page.keyboard.press("Home");
  await expect.poll(scrolled).toBe(0);
  await app.row(/Webhook outage/, app.sidebar).focus();
  await page.keyboard.press("ArrowDown");
  await expect(app.row(/Webhook outage/, app.sidebar)).not.toBeFocused();
  expect(await scrolled()).toBe(0);
});

guideCase("kb-sr", "Screen reader pass (names)", ["library", "artifact"], async ({ app, page }) => {
  // The spoken pass is manual; this checks what a screen reader would read.
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toHaveAccessibleName(/Checkout redesign, .+, .+ ago/);
  const names = await page.getByRole("link").evaluateAll((els) => els.map((e) => e.textContent ?? ""));
  for (const n of names) expect(n).not.toMatch(/##/);
  await app.open("a3");
  await page.keyboard.press("r");
  await page.keyboard.press("1");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("status").filter({ hasText: /./ }).first()).toBeAttached();
  await app.card("Which job queue").getByRole("button", { name: "Answer again" }).click();
});

guideCase("kb-motion", "Reduced motion", ["library"], async ({ app, page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await app.gotoLibrary();
  const moving = await page.evaluate(
    () =>
      [...document.querySelectorAll("*")].filter((el) => {
        const s = getComputedStyle(el);
        return (
          (s.animationName !== "none" && s.animationPlayState === "running" && parseFloat(s.animationDuration) > 0.01) ||
          parseFloat(s.transitionDuration) > 0.01
        );
      }).length,
  );
  expect(moving).toBe(0);
});
