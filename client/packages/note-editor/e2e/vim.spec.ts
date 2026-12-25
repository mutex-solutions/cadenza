// Vim keys: the everyday commands, that plain typing is untouched while the switch is off, and that normal
// mode takes no text from a composing keyboard.
import { type Page, expect, test } from "@playwright/test";
import { composeHalf, composeWords, focus, load, open, select, surface, text } from "./pages.ts";

const START = "one two three\nsecond line\nthird";
const mode = (page: Page) => page.evaluate(() => window.noteTest!.vimMode());

test.describe("with Vim keys on", () => {
  test.beforeEach(async ({ page }) => {
    await open(page, "vim=1");
    await expect.poll(() => mode(page)).toBe("normal");
    await load(page, START);
    await focus(page);
    await select(page, 0);
    await expect.poll(() => mode(page)).toBe("normal");
  });

  test("x, u and Ctrl-R", async ({ page }) => {
    await page.keyboard.type("x");
    await expect.poll(() => text(page)).toBe(START.slice(1));
    await page.keyboard.type("u");
    await expect.poll(() => text(page)).toBe(START);
    await page.keyboard.press("Control+r");
    await expect.poll(() => text(page)).toBe(START.slice(1));
  });

  test("dd, p, counts and moving by line", async ({ page }) => {
    await page.keyboard.type("dd");
    await expect.poll(() => text(page)).toBe("second line\nthird");
    await page.keyboard.type("jp");
    await expect.poll(() => text(page)).toBe("second line\nthird\none two three");
    await page.keyboard.type("gg2dd");
    await expect.poll(() => text(page)).toBe("one two three");
  });

  test("cw, A, o and Escape back to normal mode without leaving the page", async ({ page }) => {
    const escapes = page.evaluate(
      () =>
        new Promise<number>((done) => {
          let seen = 0;
          document.body.addEventListener("keydown", (e) => (e.key === "Escape" ? seen++ : e.key === "F9" && done(seen)));
        }),
    );
    await page.keyboard.type("wcw");
    await expect.poll(() => mode(page)).toBe("insert");
    await page.keyboard.type("TWO");
    await page.keyboard.press("Escape");
    await expect.poll(() => mode(page)).toBe("normal");
    await expect.poll(() => text(page)).toBe("one TWO three\nsecond line\nthird");
    await page.keyboard.type("A!");
    await page.keyboard.press("Escape");
    await page.keyboard.type("onew");
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await expect.poll(() => text(page)).toBe("one TWO three!\nnew\nsecond line\nthird");
    await expect(surface(page)).toBeFocused();
    expect(await page.evaluate(() => window.noteTest!.modes)).toEqual([
      "normal",
      "insert",
      "normal",
      "insert",
      "normal",
      "insert",
      "normal",
    ]);
    // No Escape reached the app around the editor, where it could mean "go back".
    await page.keyboard.press("F9");
    expect(await escapes).toBe(0);
  });

  test("visual mode, d with a move, G", async ({ page }) => {
    await page.keyboard.type("v");
    await expect.poll(() => mode(page)).toBe("visual");
    await page.keyboard.type("ed");
    await expect.poll(() => text(page)).toBe(" two three\nsecond line\nthird");
    await page.keyboard.type("Gdw");
    await expect.poll(() => text(page)).toBe(" two three\nsecond line\n");
    await page.keyboard.type("gg0d$");
    await expect.poll(() => text(page)).toBe("\nsecond line\n");
  });

  test("a composing keyboard in normal mode types nothing, and commands still work after it", async ({ page }) => {
    const cdp = await page.context().newCDPSession(page);
    await composeWords(cdp, ["được"]);
    await expect.poll(() => page.evaluate(() => window.noteTest!.composing())).toBe(false);
    expect(await text(page)).toBe(START);
    await expect(surface(page)).toHaveText(START.replaceAll("\n", ""));
    await page.keyboard.type("x");
    await expect.poll(() => text(page)).toBe(START.slice(1));
  });

  test("a half-made word in normal and in visual mode leaves the text and what is drawn alone", async ({ page }) => {
    const cdp = await page.context().newCDPSession(page);
    await composeHalf(cdp, "Tiê");
    await cdp.send("Input.insertText", { text: "Tiêng " });
    expect(await text(page)).toBe(START);
    await page.keyboard.type("v");
    await expect.poll(() => mode(page)).toBe("visual");
    await composeHalf(cdp, "đu");
    await cdp.send("Input.insertText", { text: "đu" });
    await expect.poll(() => page.evaluate(() => window.noteTest!.composing())).toBe(false);
    expect(await text(page)).toBe(START);
    await expect(surface(page)).toHaveText(START.replaceAll("\n", ""));
    expect(await page.evaluate(() => window.noteTest!.changes)).toEqual([]);
  });

  test("Telex in insert mode, then Escape", async ({ page }) => {
    await page.keyboard.type("i");
    const cdp = await page.context().newCDPSession(page);
    await composeWords(cdp, ["Tiếng", "Việt"]);
    await page.keyboard.press("Escape");
    await expect.poll(() => mode(page)).toBe("normal");
    await expect.poll(() => text(page)).toBe(`Tiếng Việt${START}`);
  });

  test(":w and :q go to the page around the editor", async ({ page }) => {
    await page.keyboard.type(":w");
    await page.keyboard.press("Enter");
    await page.keyboard.type(":q");
    await page.keyboard.press("Enter");
    await page.keyboard.type(":wq");
    await page.keyboard.press("Enter");
    await expect.poll(() => page.evaluate(() => window.noteTest!.commands)).toEqual(["save", "leave", "save", "leave"]);
    expect(await text(page)).toBe(START);
  });

  test("switched off again, letters are letters", async ({ page }) => {
    await page.evaluate(() => window.noteTest!.setVim(false));
    expect(await mode(page)).toBe("off");
    await page.keyboard.type("dd");
    await expect.poll(() => text(page)).toBe(`dd${START}`);
  });
});

test("with the switch off, letters are letters, Escape does nothing and a composing keyboard writes", async ({ page }) => {
  await open(page);
  await focus(page);
  await page.keyboard.type("ddxu");
  await page.keyboard.press("Escape");
  await page.keyboard.type("jk");
  const cdp = await page.context().newCDPSession(page);
  await composeWords(cdp, ["được"]);
  await expect.poll(() => text(page)).toBe("ddxujkđược");
  expect(await mode(page)).toBe("off");
});
