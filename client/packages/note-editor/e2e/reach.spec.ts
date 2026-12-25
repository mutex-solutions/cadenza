// What a screen reader and a keyboard get: the page's name, checklist items as tick boxes with a name and a
// state, a key that ticks the caret's line, a sentence that says what happened, and Find.
import { expect, test } from "@playwright/test";
import { focus, load, open, select, surface, text } from "./pages.ts";

test("the page says what it is to a screen reader", async ({ page }) => {
  await open(page);
  const box = page.getByRole("textbox", { name: "Canvas text" });
  await expect(box).toBeVisible();
  await expect(box).toHaveAttribute("aria-multiline", "true");
  await expect(box).toHaveAttribute("spellcheck", "true");
  await expect(box).toHaveAttribute("autocapitalize", "sentences");
});

test("a checklist item is a tick box named after its text, with its state", async ({ page }) => {
  await open(page);
  await load(page, "top\n- [ ] buy milk\n- [x] call **Long**\n- [ ] ");
  await select(page, 0);
  await expect(page.getByRole("checkbox", { name: "buy milk" })).not.toBeChecked();
  await expect(page.getByRole("checkbox", { name: "call **Long**" })).toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Checklist item" })).toHaveCount(1);
  // Tab leaves the page in one step: the boxes are not stops on the way.
  for (const box of await page.getByRole("checkbox").all()) await expect(box).toHaveAttribute("tabindex", "-1");
});

const ANDROID_KEY = "Chrome on Android hands Ctrl+Return to a page as a plain Return; there the Tick button and a touch tick";

test("the caret's line is ticked from the keyboard", async ({ page, isMobile }) => {
  test.skip(isMobile, ANDROID_KEY);
  await open(page);
  await load(page, "top\n- [ ] buy milk\nplain");
  await focus(page);
  await select(page, 10);
  await page.keyboard.press("ControlOrMeta+Enter");
  await expect.poll(() => text(page)).toBe("top\n- [x] buy milk\nplain");
  await expect(page.getByRole("status")).toHaveText("Done: buy milk");
  // On a line that is no checklist item the key does nothing.
  await select(page, 24);
  await page.keyboard.press("ControlOrMeta+Enter");
  await page.keyboard.type("!");
  expect(await text(page)).toBe("top\n- [x] buy milk\nplain!");
  await expect(page.getByRole("status")).toHaveText("Done: buy milk");
});

test("a Tick button can tick the caret's line, and a sentence says what the item is now", async ({ page }) => {
  await open(page);
  await load(page, "top\n- [ ] buy milk");
  const said = page.getByRole("status");
  await expect(said).toHaveAttribute("aria-live", "polite");
  await focus(page);
  await select(page, 10);
  expect(await page.evaluate(() => window.noteTest!.toggleTick())).toBe(true);
  await expect.poll(() => text(page)).toBe("top\n- [x] buy milk");
  await expect(said).toHaveText("Done: buy milk");
  expect(await page.evaluate(() => window.noteTest!.toggleTick())).toBe(true);
  await expect(said).toHaveText("Not done: buy milk");
  expect(await text(page)).toBe("top\n- [ ] buy milk");
  // The sentence is for the ear only, and no part of the text.
  expect(await said.evaluate((el) => el.getBoundingClientRect().width)).toBeLessThanOrEqual(1);
  expect(await surface(page).evaluate((el, s) => el.contains(s), await said.elementHandle())).toBe(false);
  // On a line that is no checklist item the button's method says no and nothing is said.
  await select(page, 1);
  expect(await page.evaluate(() => window.noteTest!.toggleTick())).toBe(false);
  await expect(said).toHaveText("Not done: buy milk");
  expect(await text(page)).toBe("top\n- [ ] buy milk");
});

test("a tick by touch says the same sentence", async ({ page }) => {
  await open(page);
  await load(page, "top\n- [ ] buy milk");
  await select(page, 0);
  await page.getByRole("checkbox").click();
  await expect(page.getByRole("status")).toHaveText("Done: buy milk");
});

test("Find opens from the keyboard, steps through what it found, replaces, and closes back into the text", async ({ page }) => {
  await open(page);
  await load(page, "one fish\ntwo fish\nred Fish");
  await focus(page);
  await select(page, 0);
  await page.keyboard.press("ControlOrMeta+f");
  const find = page.getByRole("textbox", { name: "Find" });
  await expect(find).toBeFocused();
  await find.pressSequentially("fish");
  await page.keyboard.press("Enter");
  await expect.poll(() => page.evaluate(() => window.noteTest!.selection())).toMatchObject({ from: 4, to: 8 });
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await expect.poll(() => page.evaluate(() => window.noteTest!.selection())).toMatchObject({ from: 13, to: 17 });
  await expect(page.getByRole("button", { name: "Previous" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Match case" })).toBeVisible();
  for (const hidden of ["regexp", "by word", "all"]) await expect(page.getByText(hidden, { exact: true })).toBeHidden();
  await page.getByRole("textbox", { name: "Replace" }).pressSequentially("cá");
  await page.getByRole("button", { name: "Replace all" }).click();
  await expect.poll(() => text(page)).toBe("one cá\ntwo cá\nred cá");
  await page.getByRole("checkbox", { name: "Match case" }).check();
  await page.keyboard.press("Escape");
  await expect(find).toHaveCount(0);
  await expect(surface(page)).toBeFocused();
  await page.keyboard.press("ControlOrMeta+z");
  await expect.poll(() => text(page)).toBe("one fish\ntwo fish\nred Fish");
});
