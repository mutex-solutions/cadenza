// Another version of the note arrives while somebody writes in it: the caret and undo stay, and nothing is
// applied in the middle of a word or of a drag.
import { expect, test } from "@playwright/test";
import { caret, composeHalf, focus, load, open, select, surface, text } from "./pages.ts";

const applied = (page: import("@playwright/test").Page) => page.evaluate(() => window.noteTest!.applied.slice());
const caretTop = (page: import("@playwright/test").Page) =>
  page.evaluate(() => Math.round(window.getSelection()!.getRangeAt(0).getBoundingClientRect().top));
/** Where the caret is once the editor has done scrolling it into view: the same place in two frames running. */
const restingCaretTop = (page: import("@playwright/test").Page) =>
  page.evaluate(async () => {
    const top = () => Math.round(window.getSelection()!.getRangeAt(0).getBoundingClientRect().top);
    let last = top();
    for (let same = 0; same < 2;) {
      await new Promise((frame) => requestAnimationFrame(frame));
      const now = top();
      same = now === last ? same + 1 : 0;
      last = now;
    }
    return last;
  });

test("lines from another version come in around the caret, which stays in its sentence and at its place on the screen", async ({
  page,
}) => {
  const lines = Array.from({ length: 120 }, (_, i) => `line ${i}`);
  await open(page);
  await load(page, lines.join("\n"));
  await focus(page);
  const mine = lines.slice(0, 60).join("\n").length + 1 + "line".length;
  await select(page, mine);
  await page.keyboard.type("!");
  const before = await text(page);
  const top = await restingCaretTop(page);
  const next = before.replace("line 2\n", "line 2\nfrom the agent\nand one more\n").replace("line 100", "line one hundred");
  await page.evaluate(([n, f]) => window.noteTest!.version(n!, f!), [next, before]);
  await expect.poll(() => text(page)).toBe(next);
  expect(await applied(page)).toEqual([true]);
  expect(next.slice(0, await caret(page)).endsWith("\nline!")).toBe(true);
  await expect.poll(() => caretTop(page)).toBe(top);
  await page.keyboard.type("?");
  expect(await text(page)).toBe(next.replace("line! 60", "line!? 60"));
});

test("undo after another version takes back only what was typed here", async ({ page }) => {
  await open(page);
  await load(page, "one\ntwo");
  await focus(page);
  await select(page, 7);
  await page.keyboard.type(" typed");
  await page.evaluate(() => window.noteTest!.version("ONE\ntwo typed\nthree", "one\ntwo typed"));
  await expect.poll(() => text(page)).toBe("ONE\ntwo typed\nthree");
  await page.keyboard.press("ControlOrMeta+z");
  await expect.poll(() => text(page)).toBe("ONE\ntwo\nthree");
  await page.keyboard.press("ControlOrMeta+z");
  expect(await text(page)).toBe("ONE\ntwo\nthree");
  expect(await page.evaluate(() => window.noteTest!.changes.at(-2))).toEqual({ fromVersion: true, composing: false });
});

test("a version waits while a keyboard composes a word, then comes in when the word is done", async ({ page }) => {
  await open(page);
  await load(page, "top\n\nend");
  await focus(page);
  await select(page, 4);
  const cdp = await page.context().newCDPSession(page);
  await composeHalf(cdp, "đươ");
  await expect.poll(() => text(page)).toBe("top\nđươ\nend");
  // Made from the text with the half word in it, as the page around the editor sees it.
  await page.evaluate(() => window.noteTest!.version("TOP\nđươ\nend", "top\nđươ\nend"));
  expect(await text(page)).toBe("top\nđươ\nend");
  expect(await applied(page)).toEqual([]);
  // The word is finished: the text is no longer what the version was made from, so it is refused, not forced in.
  await cdp.send("Input.insertText", { text: "được" });
  await expect.poll(() => applied(page)).toEqual([false]);
  expect(await text(page)).toBe("top\nđược\nend");
  await page.evaluate(() => window.noteTest!.version("TOP\nđược\nend", "top\nđược\nend"));
  await expect.poll(() => text(page)).toBe("TOP\nđược\nend");
  expect(await caret(page)).toBe(8);
});

test("a version waits while the half word stays as it is, and comes in with the word kept", async ({ page }) => {
  await open(page);
  await load(page, "top\n\nend");
  await focus(page);
  await select(page, 4);
  const cdp = await page.context().newCDPSession(page);
  await composeHalf(cdp, "Vie");
  await page.evaluate(() => window.noteTest!.version("TOP\nVie\nend", "top\nVie\nend"));
  expect(await applied(page)).toEqual([]);
  // The keyboard ends the word without changing it.
  await cdp.send("Input.insertText", { text: "Vie" });
  await expect.poll(() => applied(page)).toEqual([true]);
  expect(await text(page)).toBe("TOP\nVie\nend");
});

test("a version waits while a selection is being dragged", async ({ page }) => {
  await open(page);
  await load(page, "first line\nsecond line\nthird line");
  const box = (await surface(page).locator(".cm-line").first().boundingBox())!;
  await page.mouse.move(box.x + 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + 60, box.y + box.height / 2);
  await page.evaluate(() => window.noteTest!.version("first line\nsecond line\nTHIRD", "first line\nsecond line\nthird line"));
  expect(await text(page)).toBe("first line\nsecond line\nthird line");
  await page.mouse.up();
  await expect.poll(() => text(page)).toBe("first line\nsecond line\nTHIRD");
  const sel = await page.evaluate(() => window.noteTest!.selection());
  expect(sel.to).toBeGreaterThan(sel.from);
});

test("a version made from an older text changes nothing, and a newer call takes the place of a waiting one", async ({ page }) => {
  await open(page);
  await load(page, "now");
  await page.evaluate(() => window.noteTest!.version("theirs", "before"));
  await expect.poll(() => applied(page)).toEqual([false]);
  expect(await text(page)).toBe("now");
  await focus(page);
  await select(page, 3);
  const cdp = await page.context().newCDPSession(page);
  await composeHalf(cdp, "x");
  await page.evaluate(() => {
    window.noteTest!.version("one", "nowx");
    window.noteTest!.version("two", "nowx");
  });
  await expect.poll(() => applied(page)).toEqual([false, false]);
  await cdp.send("Input.insertText", { text: "x" });
  await expect.poll(() => applied(page)).toEqual([false, false, true]);
  expect(await text(page)).toBe("two");
});
