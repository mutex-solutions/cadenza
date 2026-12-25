import type { Page } from "@playwright/test";
import { expect, guideCase, manualCase, test } from "../src/fixtures.ts";

// Test guide group "Phone and tablet", on the web app at phone width with
// touch. The native app has its own e2e flow.

test.use({ viewport: { width: 412, height: 915 }, hasTouch: true, isMobile: true });

/** A horizontal swipe made of touch events, from x0 to x1 at height y. */
async function swipe(page: Page, x0: number, x1: number, y: number): Promise<void> {
  const client = await page.context().newCDPSession(page);
  const touch = (type: "touchStart" | "touchMove" | "touchEnd", x: number) =>
    client.send("Input.dispatchTouchEvent", { type, touchPoints: type === "touchEnd" ? [] : [{ x, y }] });
  await touch("touchStart", x0);
  for (let i = 1; i <= 8; i++) await touch("touchMove", x0 + ((x1 - x0) * i) / 8);
  await touch("touchEnd", x1);
}

guideCase("ph-basics", "Phone basics", ["library", "artifact", "phone"], async ({ app, page }) => {
  await app.gotoLibrary();
  await app.row(/Checkout redesign/).tap();
  await expect(app.crumbs).toContainText("Checkout redesign");
  await swipe(page, 2, 300, 400);
  await expect(app.heading(/^Library/)).toBeVisible();
  await page.mouse.wheel(0, -600);
  await expect(page.getByText(/Pull to check|Checking…|Up to date/).first()).toBeVisible();
});

guideCase("ph-long", "Long-press a row", ["library", "phone", "canvas"], async ({ app, page }) => {
  await app.gotoLibrary();
  // A phone's browser turns a held finger into "contextmenu"; the emulated touch here never does, so send that.
  const longPress = async (title: RegExp) => {
    // In a whole run the row can be there before it listens: press again until the menu opens.
    await expect(async () => {
      await app.row(title).first().dispatchEvent("contextmenu");
      await expect(app.menu).toBeVisible({ timeout: 1000 });
    }).toPass();
  };
  const choice = (name: string | RegExp) => app.menu.getByRole("menuitem", { name });
  // An agent's artifact can't be renamed; a canvas of yours can.
  await longPress(/Checkout redesign/);
  await expect(choice("Copy id for agents")).toBeVisible();
  await expect(choice("Rename")).toBeHidden();
  await page.keyboard.press("Escape");
  await expect(app.menu).toBeHidden();
  await longPress(/Checkout copy rules/);
  await expect(choice("Rename")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(app.heading(/^Library/)).toBeVisible();
});

guideCase("ph-fold", "Fold open (884)", ["library", "artifact", "phone"], async ({ app, page }) => {
  await page.setViewportSize({ width: 884, height: 1000 });
  await app.open("a2");
  await expect(app.sidebar).toBeHidden();
  await swipe(page, 2, 300, 500);
  await expect(app.sidebar).toBeVisible();
  await app.sidebar.getByRole("button", { name: /Hide sidebar|Sidebar/ }).click();
  await expect(app.sidebar).toBeHidden();
  await expect(app.crumbs).toContainText("Checkout tests");
});

manualCase("ph-frame", "iPhone frame", "the iPhone frame is a mock-only preview; the real app runs on a phone");
