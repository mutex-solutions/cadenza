import { expect, guideCase } from "../src/fixtures.ts";
import { tabKey } from "../src/keyboard.ts";
import { standsStill } from "../src/scrolling.ts";

// Test guide group "Keyboard and screen readers".

guideCase("kb-tab", "Tab through the app", ["library"], async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(app.row(/Checkout redesign/)).toBeVisible();
  await page.keyboard.press(tabKey(page));
  const skip = page.getByRole("link", { name: /Skip/ });
  await expect(skip).toBeFocused();
  // Following the skip link passes the header: search is the next stop.
  await page.keyboard.press("Enter");
  await expect(skip).not.toBeFocused();
  await page.keyboard.press(tabKey(page));
  await expect(app.search).toBeFocused();
  const stops: string[] = [];
  for (let i = 0; i < 6; i++) {
    await page.keyboard.press(tabKey(page));
    const stop = await page.evaluate(() => document.activeElement?.getAttribute("role") ?? document.activeElement?.tagName ?? "");
    // Past the last one, focus leaves the page.
    if (stop === "BODY") break;
    stops.push(stop);
    const ring = await page.evaluate(() => getComputedStyle(document.activeElement!).outlineStyle);
    expect(ring).not.toBe("none");
  }
  expect(stops.length).toBeGreaterThanOrEqual(3);
  expect(stops.filter((r) => r === "A" || r === "link").length).toBeLessThanOrEqual(2);
});

guideCase("kb-keys", "Every key", ["artifact", "keyboard"], async ({ app, page }) => {
  await app.open("a3");
  await page.keyboard.press("?");
  const keys = app.dialog("Keys");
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
  // The page glides down for a moment, and a Home pressed meanwhile is lost.
  await standsStill(page);
  await page.keyboard.press("Home");
  await expect.poll(scrolled).toBe(0);
  // A row with another under it (Webhook outage is the last one).
  await app.row(/Checkout redesign/, app.sidebar).focus();
  await page.keyboard.press("ArrowDown");
  await expect(app.row(/Checkout redesign/, app.sidebar)).not.toBeFocused();
  await expect(app.sidebar.getByRole("link").and(page.locator(":focus"))).toHaveCount(1);
  expect(await scrolled()).toBe(0);
});

guideCase("kb-sr", "Screen reader pass (names)", ["library", "artifact"], async ({ app, page }) => {
  // The spoken pass is manual; this checks what a screen reader would read.
  await app.gotoLibrary();
  // Seeded moments ago, so "just now" rather than "2 hours ago".
  await expect(app.row(/Checkout redesign/)).toHaveAccessibleName(
    /^Checkout redesign, .+, .+, (just now|.+ ago)(, (new|updated|updated since you opened it))?$/,
  );
  const names = await page.getByRole("link").evaluateAll((els) => els.map((e) => e.textContent ?? ""));
  for (const n of names) expect(n).not.toMatch(/##/);
  for (const h of await page.getByRole("heading").all()) await expect(h).not.toHaveAccessibleName(/##/);
  await app.open("a3");
  await page.keyboard.press("r");
  await page.keyboard.press("1");
  await app.card("Which job queue").getByRole("button", { name: "Send" }).press("Enter");
  await expect(page.getByRole("status").filter({ hasText: "Sent to Codex" }).first()).toBeAttached();
  // The agent has not picked it up: Change takes the answer back for the other cases.
  await app
    .card(/You answered/)
    .getByRole("button", { name: "Change" })
    .click();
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
