// Exercise the real editor: the component tests replace its canvas.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { writingTest as test, type World } from "./world.ts";

async function board(page: Page, { token, url }: World) {
  await page.context().addCookies([{ name: sessionCookie, value: token, url }]);
  await page.goto(url);
  await page.getByRole("button", { name: "Not now", exact: true }).click();
  await page.getByRole("button", { name: "Add a note or files" }).first().click();
  await page.getByRole("menuitem", { name: "New drawing" }).click();
  await page.locator(".draw-board canvas").last().waitFor();
  await page.locator(".draw-bar").getByText("Done").press("Tab");
  const canvas = page.locator(".draw-board .excalidraw-container");
  await expect(canvas).toBeFocused();
  return canvas;
}

for (const key of ["r", "d", "o"])
  test(`Enter places the chosen shape (${key}) and leaves it selected for editing`, async ({ page, empty }) => {
    const canvas = await board(page, empty);
    await canvas.press(key);
    await page.keyboard.press("Enter");
    const save = page.locator(".draw-bar").getByText("Save", { exact: true });
    expect(await save.isEnabled(), "shape enables Save").toBe(true);
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("Enter");
    await expect(page.locator("textarea.excalidraw-wysiwyg")).toBeVisible();
  });

test("the board has a focus ring and its menu takes and returns focus", async ({ page, empty }) => {
  const canvas = await board(page, empty);
  expect.soft(await canvas.locator("canvas.interactive").evaluate((el) => getComputedStyle(el).outlineStyle)).toBe("solid");
  await canvas.press("r");
  await page.keyboard.press("Enter");
  await page.keyboard.press("Tab");
  const menu = page.locator(".main-menu-trigger");
  await expect(menu).toBeFocused();
  expect.soft(await menu.getAttribute("aria-label")).toBe("Menu");
  await page.keyboard.press("Enter");
  const item = page.getByTestId("clear-canvas-button");
  expect(await item.isVisible(), "Enter opens the menu instead of editing the selection").toBe(true);
  expect.soft(await item.evaluate((el) => el === document.activeElement)).toBe(true);
  await page.keyboard.press("ArrowDown");
  expect.soft(await item.evaluate((el) => el === document.activeElement)).toBe(true);
  await page.keyboard.press("Escape");
  await expect(menu).toBeFocused();
  expect(await item.isVisible()).toBe(false);
  await page.keyboard.press("ArrowUp");
  expect(await item.isVisible()).toBe(true);
  await expect(item).toBeFocused();
  await page.keyboard.press("Escape");
});

test("all drawing tools fit at double text size on a narrow screen", async ({ page, empty }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await board(page, empty);
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  const more = page.locator(".App-toolbar__extra-tools-trigger");
  expect(await more.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThanOrEqual(390);
  const tools = page.locator(".App-toolbar-container .ToolIcon, .App-toolbar__extra-tools-trigger");
  expect(
    await tools.evaluateAll((icons) =>
      icons.every((icon) => {
        const { x, y, width, height } = icon.getBoundingClientRect();
        const hit = document.elementFromPoint(x + width / 2, y + height / 2);
        return icon.contains(hit) || hit?.contains(icon);
      }),
    ),
  ).toBe(true);
  await more.click();
  await expect(page.getByTestId("toolbar-frame")).toBeVisible();
});
