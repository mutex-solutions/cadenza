import type { Locator, Page } from "@playwright/test";
import type { App } from "../src/app.ts";
import { expect, test } from "../src/fixtures.ts";
import { expectNothingOpened, expectRing, focused, path, press, scrolled, tabKey } from "../src/keyboard.ts";

// Settings, Clients and Admin by keyboard only, and the whole app with single-key shortcuts turned off (by keyboard too).

const firstRow = (page: Page) => page.locator(".lib-main [data-keylist] [data-row]").first();
const pathname = (page: Page) => new URL(page.url()).pathname;

/** Tab until `to` has focus: a few stops at most. */
async function tabTo(page: Page, to: Locator): Promise<void> {
  for (let i = 0; i < 6 && !(await to.evaluate((el) => el === document.activeElement)); i++) await press(page, tabKey(page));
  await expect(to).toBeFocused();
}

test("g s lands on the open section; j k, g g and G move through the sections, o and enter open one", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(firstRow(page)).toBeVisible();
  await press(page, "g", "s");
  await expect.poll(() => path(page)).toBe("/settings");
  await expect(focused(page)).toHaveAttribute("href", "/settings/appearance");
  await expect(focused(page)).toHaveAttribute("aria-current", "page");
  await expectRing(page);
  const sections = page.locator("#main nav[data-keylist] a");
  // Moving does not open: the section on screen stays until o or enter.
  await press(page, "j");
  await expect(focused(page)).toHaveAttribute("href", "/settings/keyboard");
  expect(path(page)).toBe("/settings");
  await press(page, "k");
  await expect(focused(page)).toHaveAttribute("href", "/settings/appearance");
  await press(page, "Shift+G");
  await expect(sections.last()).toBeFocused();
  await press(page, "g", "g");
  await expect(sections.first()).toBeFocused();
  await press(page, "ArrowDown", "o");
  await expect.poll(() => path(page)).toBe("/settings/keyboard");
  await expect(page.getByRole("heading", { level: 1, name: "Keyboard" })).toBeFocused();
  // From the section, j goes on from its cell in the list.
  await press(page, "j");
  await expect(focused(page)).toHaveAttribute("href", "/settings/notes");
  await press(page, "Enter");
  await expect.poll(() => path(page)).toBe("/settings/notes");
  await expect(page.getByRole("heading", { level: 1, name: "Notes" })).toBeFocused();
  // u goes back to the section before, with focus on the cell that was left.
  await press(page, "u");
  await expect.poll(() => path(page)).toBe("/settings/keyboard");
  await expect(focused(page)).toHaveAttribute("href", "/settings/notes");
  await expectRing(page);
});

test("g c goes to Devices, , to Settings, and esc leaves for the library", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(firstRow(page)).toBeVisible();
  await press(page, "g", "c");
  await expect.poll(() => path(page)).toBe("/settings/clients");
  await expect(page.getByRole("heading", { level: 1, name: "Devices" })).toBeFocused();
  // Tab goes on into the section from its title.
  await press(page, tabKey(page));
  await expect(page.locator("#main :focus")).toHaveCount(1);
  await expect(page.locator("#main nav[data-keylist] :focus")).toHaveCount(0);
  await press(page, "Escape");
  await expect.poll(() => path(page)).toBe("/");
  await expect(focused(page)).toHaveAttribute("data-row", /.+/);
  await press(page, ",");
  await expect.poll(() => path(page)).toBe("/settings");
  await expect(focused(page)).toHaveAttribute("href", "/settings/appearance");
  await press(page, "Backspace");
  await expect.poll(() => path(page)).toBe("/");
  await expect(focused(page)).toHaveAttribute("data-row", /.+/);
});

test("g a lands on Admin's sections; j k move, o opens one and backspace goes back", async ({ app, page }) => {
  await app.gotoLibrary();
  await expect(firstRow(page)).toBeVisible();
  await press(page, "g", "a");
  await expect.poll(() => path(page)).toBe("/admin");
  await expect(focused(page)).toHaveAttribute("href", "/admin/users");
  await expectRing(page);
  const sections = page.getByRole("navigation", { name: "Admin sections" }).getByRole("link");
  await press(page, "j");
  await expect(focused(page)).toHaveAttribute("href", "/admin/signin");
  await press(page, "Shift+G");
  await expect(sections.last()).toBeFocused();
  await press(page, "k", "g", "g");
  await expect(sections.first()).toBeFocused();
  await press(page, "j", "o");
  await expect.poll(() => path(page)).toBe("/admin/signin");
  await expect(page.locator("#main h1:focus")).toHaveCount(1);
  await press(page, "Backspace");
  await expect.poll(() => path(page)).toBe("/admin");
  await expect(focused(page)).toHaveAttribute("href", "/admin/signin");
});

/** With the switch off: ctrl K finds, the arrows and enter open, and no letter does anything on the artifact. */
async function findAndReadWithoutLetters(app: App, page: Page): Promise<void> {
  await press(page, "Control+k");
  await expect(app.search).toBeFocused();
  await page.keyboard.type("Webhook outage");
  await expect(firstRow(page)).toHaveAttribute("data-row", app.id("a7"));
  await press(page, "ArrowDown");
  await expect(firstRow(page)).toBeFocused();
  await press(page, "Enter");
  await expect.poll(() => path(page)).toBe(`/a/${app.id("a7")}`);
  const title = page.getByRole("heading", { level: 1 }).first();
  await expect(title).toBeFocused();
  for (const k of ["j", "Shift+J", "s", "y", "c", "v", ".", "Shift+S", "Shift+G"]) await press(page, k);
  await expectNothingOpened(page);
  expect(await scrolled(page)).toBe(0);
  await expect(title).toBeFocused();
  // The browser's own keys still scroll.
  await press(page, "PageDown");
  await expect.poll(() => scrolled(page)).toBeGreaterThan(0);
  await press(page, "Backspace");
  await expect.poll(() => pathname(page)).toBe("/");
  await expect(focused(page)).toHaveAttribute("data-row", app.id("a7"));
}

/** With the switch off: the list of keys opens from the command bar and shows only what still works. */
async function keysListShowsWhatStillWorks(app: App, page: Page): Promise<void> {
  await press(page, "Control+;");
  await expect(page.getByRole("option").first()).toHaveText("Show the keys");
  await press(page, "Enter");
  const keys = app.dialog("Keys");
  await expect(keys).toContainText("Single-key shortcuts are off");
  await expect(keys.getByRole("heading", { level: 3, name: "Go to" })).toHaveCount(0);
  await expect(keys.getByText("Star or unstar")).toHaveCount(0);
  await press(page, "Escape");
  await expect(keys).toBeHidden();
}

test("with single-key shortcuts off, letters do nothing; ctrl keys, the arrows, enter, backspace and esc still work", async ({
  app,
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 500 });
  await app.gotoLibrary();
  await expect(firstRow(page)).toBeVisible();
  const toggle = page.getByRole("switch", { name: "Single-key shortcuts" });

  // Off, by keyboard.
  await press(page, "g", "s");
  await expect(focused(page)).toHaveAttribute("href", "/settings/appearance");
  await press(page, "j", "o");
  await expect.poll(() => path(page)).toBe("/settings/keyboard");
  await tabTo(page, toggle);
  await press(page, "Space");
  await expect(toggle).toHaveAttribute("aria-checked", "false");

  for (const k of ["?", ":", "/", "j", "s", "g", "l", "u", ","]) await press(page, k);
  await expectNothingOpened(page);
  expect(path(page)).toBe("/settings/keyboard");
  await expect(toggle).toBeFocused();

  // The command bar opens with ctrl ; and goes anywhere by name.
  await press(page, "Control+;");
  await expect(app.dialog("Commands")).toBeVisible();
  await page.keyboard.type("library");
  await expect(page.getByRole("option").first()).toHaveText("Go to the library");
  await press(page, "Enter");
  await expect.poll(() => path(page)).toBe("/");
  await expect(focused(page)).toHaveAttribute("data-row", /.+/);
  const row = await focused(page).getAttribute("data-row");
  await press(page, "j");
  await expect(focused(page)).toHaveAttribute("data-row", row!);
  await press(page, "ArrowDown");
  await expect(focused(page)).not.toHaveAttribute("data-row", row!);
  await press(page, "End");
  await expect(page.locator(".lib-main [data-keylist] [data-row]").last()).toBeFocused();
  await press(page, "Home");
  await expect(firstRow(page)).toBeFocused();

  await findAndReadWithoutLetters(app, page);
  await keysListShowsWhatStillWorks(app, page);

  // On again, by keyboard.
  await press(page, "Control+;");
  await page.keyboard.type("settings");
  await expect(page.getByRole("option").first()).toHaveText("Go to Settings");
  await press(page, "Enter");
  await expect.poll(() => path(page)).toBe("/settings");
  await expect(focused(page)).toHaveAttribute("href", "/settings/appearance");
  await press(page, "ArrowDown");
  await expect(focused(page)).toHaveAttribute("href", "/settings/keyboard");
  await press(page, "Enter");
  await expect.poll(() => path(page)).toBe("/settings/keyboard");
  await tabTo(page, toggle);
  await press(page, "Space");
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await press(page, "g", "l");
  // The search from before is still there, and in the address.
  await expect.poll(() => path(page)).toBe("/?q=Webhook+outage");
});
