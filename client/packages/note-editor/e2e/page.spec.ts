// The page as a whole: the title line, the theme tokens, a page that can't be edited, pictures, what the
// editor reports, and that its lazy parts stay out until asked for.
import { expect, test } from "@playwright/test";
import { composeHalf, focus, load, open, select, surface, text } from "./pages.ts";

test("the first line is the title: big, never Markdown, with words while it is empty", async ({ page }) => {
  await open(page, "title=1");
  await load(page, "\n");
  const title = page.locator(".cm-line").first();
  await expect(title).toHaveClass(/md-title/);
  await expect(title).toHaveAttribute("data-hint", "Untitled note");
  await expect(page.locator(".cm-line").nth(1)).toHaveAttribute("data-hint", "Start writing");
  await focus(page);
  await select(page, 0);
  await page.keyboard.type("# Launch ```");
  await expect(title).not.toHaveAttribute("data-hint", /./);
  await expect(page.locator(".md-h1, .md-code")).toHaveCount(0);
  const size = await title.evaluate(
    (el) => parseFloat(getComputedStyle(el).fontSize) / parseFloat(getComputedStyle(document.documentElement).fontSize),
  );
  expect(size).toBe(1.75);
  await select(page, 13);
  await page.keyboard.type("- [ ] body");
  await expect(page.locator(".cm-line").nth(1)).not.toHaveAttribute("data-hint", /./);
  await select(page, 0);
  await expect(page.getByRole("checkbox")).toHaveCount(1);
  expect(await text(page)).toBe("# Launch ```\n- [ ] body");
});

test("the words on an empty line go as soon as a keyboard starts a word there", async ({ page }) => {
  await open(page);
  const line = page.locator(".cm-line").first();
  await expect(line).toHaveAttribute("data-hint", "Start writing");
  await focus(page);
  const cdp = await page.context().newCDPSession(page);
  await composeHalf(cdp, "V");
  await expect(line).not.toHaveAttribute("data-hint", /./);
  expect(await page.evaluate(() => window.noteTest!.composing())).toBe(true);
});

test("colours, fonts and sizes are the theme's tokens and follow them when the theme changes", async ({ page }) => {
  await open(page);
  await load(page, "text and a [link](x)\n> quote");
  await select(page, 21);
  const token = (name: string) =>
    page.evaluate((n) => {
      const probe = document.createElement("i");
      probe.style.color = `var(--${n})`;
      document.body.append(probe);
      const value = getComputedStyle(probe).color;
      probe.remove();
      return value;
    }, name);
  for (const mode of ["light", "dark"]) {
    await page.evaluate((m) => document.documentElement.setAttribute("data-mode", m), mode);
    await expect(page.locator(".cm-editor")).toHaveCSS("color", await token("ink"));
    await expect(page.locator(".md-link")).toHaveCSS("color", await token("pencilText"));
    await expect(surface(page)).toHaveCSS("caret-color", await token("pencil"));
  }
  expect(await token("ink")).not.toBe("rgb(12, 12, 14)");
  await page.evaluate(() => document.documentElement.setAttribute("data-scheme", "dracula"));
  await expect(page.locator(".cm-editor")).toHaveCSS("color", await token("ink"));
  const family = await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue("--prose").trim());
  expect(await page.locator(".cm-scroller").evaluate((el) => getComputedStyle(el).fontFamily)).toBe(
    await page.evaluate((f) => {
      const probe = document.createElement("i");
      probe.style.fontFamily = f;
      return probe.style.fontFamily;
    }, family),
  );
  // Sizes are in rem: a larger text size in the app makes the page larger with it.
  const px = () => page.locator(".cm-editor").evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
  const before = await px();
  await page.evaluate(() => (document.documentElement.style.fontSize = "125%"));
  expect(await px()).toBeCloseTo(before * 1.25, 1);
});

test("a page that can't be edited takes no typing, no tick and no paste, and says so; then it can be opened up again", async ({ page }) => {
  await open(page, "readonly=1");
  await load(page, "- [ ] one\n**bold**");
  const box = page.getByRole("checkbox");
  await expect(box).toBeDisabled();
  await expect(surface(page)).toHaveAttribute("aria-readonly", "true");
  await expect(surface(page)).toHaveAttribute("contenteditable", "false");
  await surface(page).focus();
  await expect(surface(page)).toBeFocused();
  await page.keyboard.type("x");
  for (const key of ["Enter", "Backspace", "Delete", "ControlOrMeta+Enter", "ControlOrMeta+b", "Alt+ArrowUp"])
    await page.keyboard.press(key);
  expect(await page.evaluate(() => window.noteTest!.toggleTick())).toBe(false);
  await page.evaluate(() => {
    window.noteTest!.insert("typed by the page");
    window.noteTest!.insertPicture("plan.svg");
    window.noteTest!.insertChecklist();
    window.noteTest!.insertTable();
    window.noteTest!.bold();
    window.noteTest!.undo();
  });
  expect(await text(page)).toBe("- [ ] one\n**bold**");
  // Every line looks finished: no line shows its marks.
  await expect(page.locator(".md-syntax")).toHaveCount(0);
  await page.evaluate(() => window.noteTest!.setReadOnly(false));
  await expect(surface(page)).toHaveAttribute("contenteditable", "true");
  await expect(surface(page)).not.toHaveAttribute("aria-readonly", /./);
  await select(page, 18);
  await box.click();
  await expect.poll(() => text(page)).toBe("- [x] one\n**bold**");
  await page.evaluate(() => window.noteTest!.setReadOnly(true));
  await expect(box).toBeDisabled();
});

test("another version still comes into a page that can't be edited", async ({ page }) => {
  await open(page, "readonly=1");
  await load(page, "one");
  await page.evaluate(() => window.noteTest!.version("one\ntwo", "one"));
  await expect.poll(() => text(page)).toBe("one\ntwo");
});

test("a picture is drawn only from where the page says, never from the open web", async ({ page }) => {
  const asked: string[] = [];
  page.on("request", (request) => asked.push(request.url()));
  await open(page);
  await load(page, "![a](https://example.com/a.png)\n![b](//example.com/b.png)\n![c](later.png)\n<img src=https://example.com/d.png>\n");
  await select(page, 0);
  await expect(page.locator("img")).toHaveCount(0);
  await page.evaluate(() => {
    window.noteTest!.attach("later.png");
    window.noteTest!.refreshPictures();
  });
  await expect(page.locator("img.md-picture")).toHaveCount(1);
  await expect(page.locator("img.md-picture")).toHaveAttribute("alt", "c");
  expect(asked.filter((url) => url.includes("example.com"))).toEqual([]);
});

test("the editor says what changed, where the caret is, whether its line is a checklist item and its words are bold", async ({ page }) => {
  await open(page);
  await load(page, "plain\n- [ ] open\n- [x] **done**");
  await focus(page);
  await select(page, 2);
  expect(await page.evaluate(() => window.noteTest!.selections.at(-1))).toEqual({ from: 2, to: 2, task: null, bold: false, italic: false });
  await select(page, 8, 10);
  expect(await page.evaluate(() => window.noteTest!.selection())).toEqual({ from: 8, to: 10, task: "open", bold: false, italic: false });
  await select(page, 25);
  expect(await page.evaluate(() => window.noteTest!.selections.at(-1))).toEqual({
    from: 25,
    to: 25,
    task: "done",
    bold: true,
    italic: false,
  });
  const count = await page.evaluate(() => window.noteTest!.changes.length);
  await page.keyboard.type("!");
  expect(await page.evaluate(() => window.noteTest!.changes.slice(-1))).toEqual([{ fromVersion: false, composing: false }]);
  expect(await page.evaluate(() => window.noteTest!.changes.length)).toBe(count + 1);
  const cdp = await page.context().newCDPSession(page);
  await composeHalf(cdp, "đ");
  await expect.poll(() => page.evaluate(() => window.noteTest!.changes.at(-1))).toEqual({ fromVersion: false, composing: true });
});

test("Vim keys and Find are files of their own that load only when asked for", async ({ page }) => {
  const scripts: string[] = [];
  page.on("request", (request) => {
    if (request.url().endsWith(".js")) scripts.push(request.url().split("/").pop()!);
  });
  await open(page);
  await focus(page);
  await page.keyboard.type("text");
  const lazy = () => scripts.filter((name) => /vim|search|find|streamparser/.test(name));
  expect(lazy()).toEqual([]);
  await page.evaluate(() => window.noteTest!.openFind());
  expect(lazy().some((name) => name.includes("search"))).toBe(true);
  expect(lazy().some((name) => name.includes("vim"))).toBe(false);
  await page.evaluate(() => window.noteTest!.setVim(true));
  expect(lazy().some((name) => name.includes("vim"))).toBe(true);
});

test("an empty page that can't be edited does not ask for writing", async ({ page }) => {
  await open(page, "readonly=1");
  const line = page.locator(".cm-line").first();
  await expect(line).toBeVisible();
  await expect(line).not.toHaveAttribute("data-hint", /./);
  await page.evaluate(() => window.noteTest!.setReadOnly(false));
  await expect(line).toHaveAttribute("data-hint", "Start writing");
});

test("a wide table scrolls sideways by itself, all rows together and with the caret in view, and the text around it keeps to the page", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  const row = `| ${"ô rất rộng ".repeat(12)}| b |`;
  await load(page, `${"một đoạn văn dài ".repeat(20)}\n\n${row}\n| --- | --- |\n${row}\n\nend`);
  await expect(page.locator(".md-table")).toHaveCount(3);
  const widths = await page.evaluate(() => ({
    line: document.querySelector(".cm-line")!.getBoundingClientRect().width,
    page: document.querySelector(".cm-scroller")!.scrollWidth,
  }));
  expect(widths.line).toBeLessThanOrEqual(390);
  expect(widths.page).toBeLessThanOrEqual(390);
  /** How far each row is scrolled. */
  const at = () => page.locator(".md-table").evaluateAll((rows) => rows.map((el) => Math.round(el.scrollLeft)));
  const together = async () => {
    const [first, short, last] = await at();
    return first === last && short === 0 ? first : `apart: ${first} ${short} ${last}`;
  };
  // With a finger. The short row stays: it has nothing more to show, and must not pull the others back.
  await page
    .locator(".md-table")
    .first()
    .evaluate((el) => el.scrollTo({ left: 150 }));
  await expect.poll(together).toBe(150);
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  expect(await together()).toBe(150);
  // With the caret.
  await focus(page);
  const start = (await text(page)).indexOf(row);
  await select(page, start);
  await expect.poll(together).toBe(0);
  await select(page, start + row.length - 2);
  await expect.poll(together).toBeGreaterThan(300);
  await page.keyboard.type("x");
  await expect.poll(() => text(page)).toContain(`| bx |\n| --- | --- |\n${row}\n\nend`);
  // A row another version brings in is drawn where the others are.
  await page
    .locator(".md-table")
    .last()
    .evaluate((el) => el.scrollTo({ left: 150 }));
  await expect.poll(at).toEqual([150, 0, 150]);
  await page.evaluate((added) => {
    const now = window.noteTest!.text();
    window.noteTest!.version(now.replace("\n\nend", `\n${added}\n\nend`), now);
  }, row);
  await expect.poll(at).toEqual([150, 0, 150, 150]);
});

test("Find's controls are big enough for a finger on a phone", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  await page.evaluate(() => window.noteTest!.openFind());
  const controls = page.locator(".cm-search .cm-textfield:visible, .cm-search .cm-button:visible, .cm-search [name=close]");
  await expect(controls.first()).toBeVisible();
  const boxes = await controls.evaluateAll((all) => all.map((el) => el.getBoundingClientRect().height));
  expect(Math.min(...boxes)).toBeGreaterThanOrEqual(44);
});

test("Close has its own place beside Find's fields, also with large text on a narrow page", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  // The web app's fields and buttons take the letters around them.
  await page.addStyleTag({ content: "html { font-size: 200% } input, button { font: inherit }" });
  await page.evaluate(() => window.noteTest!.openFind());
  const close = (await page.locator(".cm-search [name=close]").boundingBox())!;
  const panel = (await page.locator(".cm-search").boundingBox())!;
  for (const control of await page.locator(".cm-search .cm-textfield, .cm-search .cm-button:visible").all()) {
    const box = (await control.boundingBox())!;
    expect(box.x + box.width).toBeLessThanOrEqual(close.x);
  }
  expect(close.x + close.width).toBeLessThanOrEqual(panel.x + panel.width);
});

test("the words of an empty title push the page's first words down when they need two lines, and the caret stays before them", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page, "title=1");
  await page.addStyleTag({ content: "html { font-size: 300% }" });
  await load(page, "\n");
  const [title, body] = await page
    .locator(".cm-line")
    .evaluateAll((all) => all.map((el) => el.getBoundingClientRect().toJSON() as DOMRect));
  const lineHeight = await page.locator(".md-title").evaluate((el) => parseFloat(getComputedStyle(el).lineHeight));
  expect(title!.height).toBeGreaterThan(lineHeight * 1.9);
  expect(body!.top).toBeGreaterThanOrEqual(title!.bottom);
  // What is typed starts where the words start.
  const start = await page.locator(".md-title br").evaluate((el) => el.getBoundingClientRect().left);
  expect(Math.abs(start - title!.left)).toBeLessThan(2);
});

test("a drawn picture stands for its line until the caret comes there", async ({ page }) => {
  await open(page);
  await load(page, "top\n\n![c](later.png)\n\nend");
  await select(page, 0);
  await expect(surface(page)).toContainText("![c](later.png)");
  await page.evaluate(() => {
    window.noteTest!.attach("later.png");
    window.noteTest!.refreshPictures();
  });
  await expect(page.locator("img.md-picture")).toHaveCount(1);
  await expect(surface(page)).not.toContainText("later.png");
  // Down from the top reaches it by keyboard.
  await focus(page);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await expect(surface(page)).toContainText("![c](later.png)");
  expect(await text(page)).toBe("top\n\n![c](later.png)\n\nend");
});

test("tick boxes grow with the text", async ({ page }) => {
  await open(page);
  await load(page, "top\n- [ ] milk");
  await select(page, 0);
  const width = () => page.locator(".md-box").evaluate((el) => el.getBoundingClientRect().width);
  const before = await width();
  await page.addStyleTag({ content: "html { font-size: 200% }" });
  expect(await width()).toBeCloseTo(before * 2, 0);
});

test("a tick box is an outline until it is ticked, in the theme's own colours", async ({ page }) => {
  await open(page);
  await load(page, "top\n- [ ] milk\n- [x] eggs");
  await select(page, 0);
  const boxes = page.locator(".md-box");
  await expect(boxes).toHaveCount(2);
  await expect(boxes.first()).toHaveCSS("appearance", "none");
  await expect(boxes.first()).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
  await expect(boxes.last()).not.toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
});
