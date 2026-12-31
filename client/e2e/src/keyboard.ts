import { expect, type Locator, type Page } from "@playwright/test";

/** What the keyboard-only specs share: pressing keys in a row and reading where focus and the page are. */

/** In Safari on a Mac, Option-Tab includes links and buttons in the tab order. */
export function tabKey(page: Page): string {
  return process.platform === "darwin" && page.context().browser()?.browserType().name() === "webkit" ? "Alt+Tab" : "Tab";
}

/** Presses keys one after the other, the way a hand does: "g", "s" is g then s. */
export async function press(page: Page, ...keys: string[]): Promise<void> {
  for (const k of keys) await page.keyboard.press(k);
}

export function focused(page: Page): Locator {
  return page.locator(":focus");
}

export function path(page: Page): string {
  const u = new URL(page.url());
  return u.pathname + u.search;
}

/** How far the window is scrolled. */
export function scrolled(page: Page): Promise<number> {
  return page.evaluate(() => Math.round(window.scrollY));
}

/** Focus is on something a sighted reader can find: one element, with a ring. */
export async function expectRing(page: Page): Promise<void> {
  await expect(focused(page)).toHaveCount(1);
  await expect.poll(() => page.evaluate(() => getComputedStyle(document.activeElement ?? document.body).outlineStyle)).toBe("solid");
}

/** Nothing opened and nothing was said: no dialog, no menu, no message. */
export async function expectNothingOpened(page: Page): Promise<void> {
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("menu")).toHaveCount(0);
  await expect(page.locator(".toast.on")).toHaveCount(0);
}
