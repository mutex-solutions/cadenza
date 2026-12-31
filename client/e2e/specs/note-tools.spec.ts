// The buttons over a note and its keys, with words selected as a person selects them. Runs in Chromium, Firefox and WebKit.
import type { Page } from "@playwright/test";
import { canvasText, canvasTexts, writeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

const press = (page: Page, name: string) =>
  page.getByRole("toolbar", { name: "Insert" }).getByRole("button", { name, exact: true }).click();
const lines = (page: Page) => page.locator(".cm-line").allInnerTexts();
const shows = (page: Page) => expect.poll(async () => (await lines(page)).map((line) => line.replace(/\n$/, "")));

/** Opens a new note with two lines under its title, the caret at the end of the last one. */
async function start(page: Page): Promise<void> {
  await page.goto("/new");
  await writeCanvas(page, "Shopping\nmilk and\nbread");
}

test("Checklist makes items of the selected lines, and Undo gives them back", async ({ page, cadenza }) => {
  await start(page);
  await page.keyboard.press("Shift+ArrowUp");
  await page.keyboard.press("Shift+Home");
  await press(page, "Checklist");
  const texts = () => canvasTexts(cadenza.owner.client);
  await expect.poll(texts).toEqual(["- [ ] milk and\n- [ ] bread\n"]);
  await expect(canvasText(page)).toBeFocused();
  await press(page, "Undo");
  await expect.poll(texts).toEqual(["milk and\nbread\n"]);
});

test("Table goes below the selected words, and a second one below the first", async ({ page, cadenza }) => {
  await start(page);
  await page.keyboard.press("Shift+Home");
  await press(page, "Table");
  await page.keyboard.type("a");
  await press(page, "Table");
  await page.keyboard.type("b");
  const table = (cell: string) => `| ${cell} |  |\n| --- | --- |\n|  |  |\n`;
  await expect.poll(() => canvasTexts(cadenza.owner.client)).toEqual([`milk and\nbread\n\n${table("a")}\n${table("b")}`]);
});

test("a picture goes below the selected words", async ({ page, cadenza }) => {
  await start(page);
  await page.keyboard.press("Shift+Home");
  const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
  await page.getByLabel("Choose pictures").setInputFiles({ name: "p.png", mimeType: "image/png", buffer: Buffer.from(png, "base64") });
  await expect.poll(() => canvasTexts(cadenza.owner.client)).toEqual(["milk and\nbread\n\n![Picture](p.webp)\n"]);
});

test("Bold leaves the blank after a word and the end of a line outside its marks", async ({ page, cadenza }) => {
  await start(page);
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("Home");
  for (let i = 0; i < 5; i++) await page.keyboard.press("Shift+ArrowRight");
  await page.keyboard.press("ControlOrMeta+b");
  const texts = () => canvasTexts(cadenza.owner.client);
  await expect.poll(texts).toEqual(["**milk** and\nbread\n"]);
  await page.keyboard.press("ControlOrMeta+b");
  await expect.poll(texts).toEqual(["milk and\nbread\n"]);
  await page.keyboard.press("Home");
  await page.keyboard.press("Shift+ArrowDown");
  await page.keyboard.press("ControlOrMeta+i");
  await expect.poll(texts).toEqual(["*milk and*\nbread\n"]);
});

test("what is typed after Tick and Untick goes into the text", async ({ page, cadenza }) => {
  await start(page);
  await press(page, "Checklist");
  await page.keyboard.type("eggs");
  await press(page, "Tick");
  await expect(canvasText(page)).toBeFocused();
  await page.keyboard.type(" and");
  await press(page, "Untick");
  await page.keyboard.type(" ham");
  await expect.poll(() => canvasTexts(cadenza.owner.client)).toEqual(["milk and\nbread\n- [ ] eggs and ham\n"]);
});

test("the redo keys bring back what Undo took, also with Caps Lock on", async ({ page }) => {
  await start(page);
  await page.keyboard.press("Enter");
  await page.keyboard.type("eggs");
  const all = ["Shopping", "milk and", "bread", "eggs", ""];
  await shows(page).toEqual(all);
  for (const [undo, redo] of ["zZ", "Zz"]) {
    await page.keyboard.press(`ControlOrMeta+${undo}`);
    await shows(page).not.toEqual(all);
    await page.keyboard.press(`ControlOrMeta+Shift+${redo}`);
    await shows(page).toEqual(all);
  }
});
