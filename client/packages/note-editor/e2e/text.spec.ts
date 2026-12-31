// Text comes back byte for byte, the live look, lists, undo, paste and typing through a composing keyboard.
import { expect, test } from "@playwright/test";
import { BYTE_FIXTURES, sampleDoc } from "../src/test/sample.ts";
import { bytes, composeHalf, composeWords, focus, load, open, select, surface, text } from "./pages.ts";

test("every tricky text comes back byte for byte, untouched and after an edit that is taken back", async ({ page }) => {
  await open(page);
  for (const [name, fixture] of Object.entries(BYTE_FIXTURES)) {
    await load(page, fixture);
    await expect.poll(async () => bytes(await text(page)), `${name}, untouched`).toBe(bytes(fixture));
    await focus(page);
    const end = fixture.indexOf("\n") < 0 ? fixture.length : fixture.indexOf("\n");
    for (const at of [0, fixture.endsWith("\r\n") ? end - 1 : end, fixture.length]) {
      await select(page, at);
      await page.keyboard.type("q");
      await expect
        .poll(async () => bytes(await text(page)), `${name}, typed at ${at}`)
        .toBe(bytes(`${fixture.slice(0, at)}q${fixture.slice(at)}`));
      await page.keyboard.press("Backspace");
      await expect.poll(async () => bytes(await text(page)), `${name}, taken back at ${at}`).toBe(bytes(fixture));
    }
  }
});

test("the 2,000-line page comes back byte for byte after typing in the middle, and only the lines in view are in the page", async ({
  page,
}) => {
  await open(page, "doc=sample");
  const sample = sampleDoc();
  expect(sample.split("\n")).toHaveLength(2000);
  await expect.poll(async () => bytes(await text(page))).toBe(bytes(sample));
  const middle = sample.indexOf("\n", sample.length / 2);
  await focus(page);
  await select(page, middle);
  await page.keyboard.type(" thêm chữ");
  await select(page, sample.length + 9);
  await select(page, 0);
  await expect.poll(async () => bytes(await text(page))).toBe(bytes(`${sample.slice(0, middle)} thêm chữ${sample.slice(middle)}`));
  expect(await page.evaluate(() => window.noteTest!.nodes())).toBeLessThan(600);
});

test("text with a line break put in under a long note joins no lines above, where the top is out of view", async ({ page }) => {
  const doc = `${Array.from({ length: 400 }, (_, i) => `line ${i}\n`).join("")}last`;
  await open(page);
  await load(page, doc);
  await focus(page);
  await select(page, doc.length);
  await expect.poll(() => page.locator(".cm-line").first().textContent()).not.toBe("line 0");
  await page.keyboard.insertText("\n\nBack online.");
  await expect.poll(async () => bytes(await text(page))).toBe(bytes(`${doc}\n\nBack online.`));
  await page.keyboard.press("ControlOrMeta+z");
  await expect.poll(async () => bytes(await text(page))).toBe(bytes(doc));
});

test("a line looks finished until the caret is on it", async ({ page }) => {
  const doc = "intro\n## Heading **bold**\n\n| a | b |\n| - | - |\n\n![Sơ đồ](plan.svg)\n";
  await open(page);
  await load(page, doc);
  await select(page, 0);
  const heading = page.locator(".md-h2");
  await expect(heading).toHaveText("Heading bold");
  await expect(heading.getByText("##")).toBeHidden();
  await expect(heading.locator(".md-strong")).toHaveCSS("font-weight", "700");
  await expect(page.locator(".md-table").first()).toHaveCSS("white-space", "pre");
  await expect(page.locator("img.md-picture")).toBeVisible();
  await expect(page.locator("img.md-picture")).toHaveAttribute("alt", "Sơ đồ");
  await select(page, 8);
  await expect(heading.getByText("##")).toBeVisible();
  await expect.poll(() => text(page)).toBe(doc);
});

test("lines below a code fence follow it when it is typed and deleted", async ({ page }) => {
  await open(page);
  await load(page, "top\n\n## Heading\n- [ ] task");
  await focus(page);
  await select(page, 4);
  await expect(page.locator(".md-h2")).toHaveCount(1);
  await page.keyboard.type("```");
  await expect(page.locator(".md-h2")).toHaveCount(0);
  await expect(page.getByRole("checkbox")).toHaveCount(0);
  await expect(page.locator(".md-code")).toHaveCount(3);
  for (let i = 0; i < 3; i++) await page.keyboard.press("Backspace");
  await expect(page.locator(".md-h2")).toHaveCount(1);
  await expect(page.getByRole("checkbox")).toHaveCount(1);
  await expect.poll(() => text(page)).toBe("top\n\n## Heading\n- [ ] task");
});

test("a tick box flips one character, and Return continues then ends a checklist", async ({ page }) => {
  await open(page);
  await load(page, "top\n- [ ] one\n- [x] two");
  await select(page, 0);
  const boxes = page.getByRole("checkbox");
  await expect(boxes).toHaveCount(2);
  await boxes.first().click();
  await expect.poll(() => text(page)).toBe("top\n- [x] one\n- [x] two");
  await boxes.nth(1).click();
  await expect.poll(() => text(page)).toBe("top\n- [x] one\n- [ ] two");
  await focus(page);
  await select(page, 23);
  await page.keyboard.press("Enter");
  // Chrome on Android takes a Return a moment later, and drops it when more keys come within a few milliseconds.
  await expect.poll(() => text(page)).toMatch(/two\n- \[ \] $/);
  await page.keyboard.type("three");
  await page.keyboard.press("Enter");
  await expect.poll(() => text(page)).toBe("top\n- [x] one\n- [ ] two\n- [ ] three\n- [ ] ");
  await page.keyboard.press("Enter");
  await expect.poll(() => text(page)).toBe("top\n- [x] one\n- [ ] two\n- [ ] three\n");
});

test("a checklist, a table and a picture go in at the caret, each on lines of its own", async ({ page }) => {
  await open(page);
  await focus(page);
  await page.keyboard.type("note");
  await page.evaluate(() => window.noteTest!.insertChecklist());
  await page.keyboard.type("buy milk");
  await page.evaluate(() => window.noteTest!.insertTable());
  await page.keyboard.type("A");
  await select(page, (await text(page)).length);
  await page.evaluate(() => window.noteTest!.insertPicture("plan.svg", "Sơ đồ"));
  await page.keyboard.type("after");
  await expect.poll(() => text(page)).toBe("note\n- [ ] buy milk\n\n| A |  |\n| --- | --- |\n|  |  |\n\n![Sơ đồ](plan.svg)\nafter");
  await expect(page.locator("img.md-picture")).toBeVisible();
});

test("undo and redo step through typing, and a tick or a picture is one step", async ({ page }) => {
  await open(page);
  await load(page, "- [ ] one");
  await focus(page);
  await select(page, 9);
  await page.keyboard.type(" two");
  await page.keyboard.press("ControlOrMeta+z");
  await expect.poll(() => text(page)).toBe("- [ ] one");
  // What a keyboard sends with Shift down.
  await page.keyboard.press("ControlOrMeta+Shift+Z");
  await expect.poll(() => text(page)).toBe("- [ ] one two");
  await page.keyboard.press("Enter");
  await page.getByRole("checkbox").click();
  await expect.poll(() => text(page)).toBe("- [x] one two\n- [ ] ");
  await page.evaluate(() => window.noteTest!.undo());
  await expect.poll(() => text(page)).toBe("- [ ] one two\n- [ ] ");
  await page.evaluate(() => window.noteTest!.insertPicture("plan.svg"));
  await expect(page.locator("img.md-picture")).toHaveCount(1);
  await page.evaluate(() => window.noteTest!.undo());
  await expect.poll(() => text(page)).toBe("- [ ] one two\n- [ ] ");
  await expect(page.locator("img.md-picture")).toHaveCount(0);
  await page.evaluate(() => window.noteTest!.redo());
  await expect(page.locator("img.md-picture")).toHaveCount(1);
});

test("the redo keys redo on every system, also with Caps Lock on", async ({ browser, baseURL }) => {
  const systems = {
    Win32: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
    "Linux x86_64": "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
    MacIntel: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
  };
  for (const [platform, userAgent] of Object.entries(systems)) {
    const context = await browser.newContext({ baseURL, userAgent });
    await context.addInitScript((p) => Object.defineProperty(navigator, "platform", { get: () => p }), platform);
    const page = await context.newPage();
    const mod = platform === "MacIntel" ? "Meta" : "Control";
    await open(page);
    await load(page, "one");
    await focus(page);
    await select(page, 3);
    await page.keyboard.type(" two");
    // Caps Lock turns the letters round: "Z" to undo, "z" with Shift to redo.
    for (const [undo, redo] of ["zZ", "Zz"]) {
      await page.keyboard.press(`${mod}+${undo}`);
      await expect.poll(() => text(page), `${platform}, undo with ${undo}`).toBe("one");
      await page.keyboard.press(`${mod}+Shift+${redo}`);
      await expect.poll(() => text(page), `${platform}, redo with ${redo}`).toBe("one two");
    }
    await context.close();
  }
});

test("Telex typing through a composing keyboard keeps every mark and the caret, and undo never splits a word", async ({ page }) => {
  await open(page);
  await load(page, "# Tiêu đề\n\n- [ ] \ncuối");
  await focus(page);
  await select(page, 17);
  const cdp = await page.context().newCDPSession(page);
  await composeWords(cdp, ["Tiếng", "Việt", "được"]);
  const want = "# Tiêu đề\n\n- [ ] Tiếng Việt được\ncuối";
  await expect.poll(async () => bytes(await text(page))).toBe(bytes(want));
  expect(await page.evaluate(() => window.noteTest!.selection())).toMatchObject({ from: 32, to: 32 });
  expect(await page.evaluate(() => window.noteTest!.composing())).toBe(false);
  // The word shows once on the page, not twice.
  await expect(surface(page)).toContainText("Tiếng Việt được");
  expect(await surface(page).evaluate((el) => (el.textContent ?? "").split("Việt").length - 1)).toBe(1);
  await page.keyboard.press("ControlOrMeta+z");
  // Undo takes whole words away, never part of one.
  expect(["", "Tiếng ", "Tiếng Việt "].map((kept) => `# Tiêu đề\n\n- [ ] ${kept}\ncuối`)).toContain(await text(page));
});

test("composing in the middle of a styled line and inside a Windows line keeps the bytes", async ({ page }) => {
  await open(page);
  await load(page, "a **đậm** b\r\nsau\r\n");
  await focus(page);
  await select(page, 5);
  const cdp = await page.context().newCDPSession(page);
  await composeWords(cdp, ["Việt"]);
  await select(page, 15);
  await composeWords(cdp, ["được"]);
  await expect.poll(async () => bytes(await text(page))).toBe(bytes("a **đViệtậm** bđược\r\nsau\r\n"));
});

test("pasted text goes in as text, with its lines", async ({ page }) => {
  await open(page);
  await load(page, "ab");
  await focus(page);
  await select(page, 1);
  await surface(page).evaluate((el) => {
    const data = new DataTransfer();
    data.setData("text/plain", "một\n- [ ] hai\n\tba  ");
    data.setData("text/html", "<h1>một</h1><ul><li>hai</li></ul><b>ba</b>");
    el.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect.poll(() => text(page)).toBe("amột\n- [ ] hai\n\tba  b");
  await expect(page.getByRole("checkbox")).toHaveCount(1);
});

for (const how of ["paste", "drop", "keyboard", "insert"] as const) {
  test(`text with line ends of other systems goes in as lines, and one undo takes it back: ${how}`, async ({ page }) => {
    await open(page);
    for (const [given, want] of [
      ["one\r\n\r\ntwo\r\n", "one\n\ntwo\n"],
      ["one\r\rtwo", "one\n\ntwo"],
    ] as const) {
      await load(page, "ab");
      await focus(page);
      await select(page, 1);
      if (how === "keyboard") await page.keyboard.insertText(given);
      else if (how === "insert") await page.evaluate((words) => window.noteTest!.insert(words), given);
      else
        await surface(page).evaluate(
          (el, [kind, words]) => {
            const data = new DataTransfer();
            data.setData("text/plain", words);
            const init = { bubbles: true, cancelable: true };
            const { left, top } = el.querySelector(".cm-line")!.getBoundingClientRect();
            const at = { clientX: left + 1, clientY: top + 5 };
            el.dispatchEvent(
              kind === "paste"
                ? new ClipboardEvent("paste", { ...init, clipboardData: data })
                : new DragEvent("drop", { ...init, ...at, dataTransfer: data }),
            );
          },
          [how, given] as const,
        );
      await expect.poll(() => text(page)).toBe(how === "drop" ? `${want}ab` : `a${want}b`);
      await page.evaluate(() => window.noteTest!.undo());
      await expect.poll(() => text(page)).toBe("ab");
    }
  });
}

test("a Windows file keeps its line ends when text is pasted into one of its lines", async ({ page }) => {
  await open(page);
  await load(page, "top\r\n\r\nend\r\n");
  await focus(page);
  await select(page, 3);
  await surface(page).evaluate((el) => {
    const data = new DataTransfer();
    data.setData("text/plain", " words");
    el.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect.poll(async () => bytes(await text(page))).toBe(bytes("top words\r\n\r\nend\r\n"));
});

test("bold and italic work from the keyboard", async ({ page }) => {
  await open(page);
  await load(page, "a word b");
  await focus(page);
  await select(page, 2, 6);
  await page.keyboard.press("ControlOrMeta+b");
  await expect.poll(() => text(page)).toBe("a **word** b");
  await page.keyboard.press("ControlOrMeta+b");
  await expect.poll(() => text(page)).toBe("a word b");
  await page.keyboard.press("ControlOrMeta+i");
  await expect.poll(() => text(page)).toBe("a *word* b");
  await load(page, "- one\n- two\nend");
  await focus(page);
  await select(page, 0, 12);
  await page.keyboard.press("ControlOrMeta+b");
  await expect.poll(() => text(page)).toBe("- **one**\n- **two**\nend");
  await page.keyboard.press("ControlOrMeta+b");
  await expect.poll(() => text(page)).toBe("- one\n- two\nend");
});

test("no button removes selected words, and typing over a selection still replaces it", async ({ page }) => {
  await open(page, "title=1");
  const doc = "Shopping\nsữa 🛒\n  - bread\nend";
  const words = [doc.indexOf("sữa"), doc.indexOf("\nend")] as const;
  const table = "|  |  |\n| --- | --- |\n|  |  |";
  for (const [press, want] of [
    ["insertChecklist", "Shopping\n- [ ] sữa 🛒\n  - [ ] bread\nend"],
    ["insertTable", `Shopping\nsữa 🛒\n  - bread\n\n${table}\n\nend`],
    ["bold", "Shopping\n**sữa 🛒**\n  - **bread**\nend"],
  ] as const) {
    await load(page, doc);
    await focus(page);
    await select(page, ...words);
    await page.evaluate((name) => window.noteTest![name](), press);
    await expect.poll(() => text(page)).toBe(want);
    await page.evaluate(() => window.noteTest!.undo());
    await expect.poll(() => text(page)).toBe(doc);
  }
  await select(page, ...words);
  await page.keyboard.type("x");
  await expect.poll(() => text(page)).toBe("Shopping\nx\nend");
});

test("a line gets its look as soon as a composing keyboard has finished it", async ({ page }) => {
  await open(page);
  await load(page, "- [ ] one\n");
  await focus(page);
  await select(page, 10);
  await expect(page.locator(".md-task")).toHaveCount(1);
  const cdp = await page.context().newCDPSession(page);
  await composeHalf(cdp, "- [ ] hai");
  await cdp.send("Input.insertText", { text: "- [ ] hai" });
  await expect.poll(() => text(page)).toBe("- [ ] one\n- [ ] hai");
  await expect(page.locator(".md-task")).toHaveCount(2);
});

test("Return starts a plain line in code and after a title, whatever the line looks like", async ({ page }) => {
  for (const [query, before, at, after] of [
    ["", "```\n- \n```", 6, "```\n- \n\n```"],
    ["", "```\n- a\n```", 7, "```\n- a\n\n```"],
    ["title=1", "1. Plan\n", 7, "1. Plan\n\n"],
  ] as const) {
    await open(page, query);
    await load(page, before);
    await focus(page);
    await select(page, at);
    await page.keyboard.press("Enter");
    await expect.poll(() => text(page)).toBe(after);
  }
});

test("Return ends a checklist in text with Windows line ends", async ({ page }) => {
  await open(page);
  for (const at of [22, 23]) {
    await load(page, "top\r\n- [ ] one\r\n- [ ] \r\nend");
    await focus(page);
    await select(page, at);
    await page.keyboard.press("Enter");
    await expect.poll(() => text(page)).toBe("top\r\n- [ ] one\r\n\r\nend");
  }
});

test("letters typed right after another note is opened stay", async ({ page }) => {
  await open(page);
  await focus(page);
  await page.keyboard.type("ab", { delay: 60 });
  await expect.poll(() => text(page)).toBe("ab");
  const reported = () => page.evaluate(() => window.noteTest!.changes.length);
  const before = await reported();
  for (const [next, want] of [
    ["", "new"],
    ["Two", "newTwo"],
  ] as const) {
    await load(page, next);
    expect(await text(page)).toBe(next);
    await focus(page);
    await page.keyboard.type("new", { delay: 60 });
    await expect.poll(() => text(page)).toBe(want);
  }
  // Opening a note is no change of it, and nothing of the note before can be undone into it.
  expect(await reported()).toBe(before + 6);
  await page.evaluate(() => {
    window.noteTest!.undo();
    window.noteTest!.undo();
  });
  expect(await text(page)).toBe("Two");
});

test("a list typed without a pause between the keys arrives whole", async ({ page }, info) => {
  test.skip(info.project.name === "phone", "Chrome on Android drops a Return that has more keys within a few milliseconds after it");
  await open(page);
  await focus(page);
  await page.keyboard.type("- [ ] một\nhai\nba\n\nhết");
  await expect.poll(() => text(page)).toBe("- [ ] một\n- [ ] hai\n- [ ] ba\nhết");
});

test("typing inside a table, letter by letter and through a composing keyboard, arrives whole", async ({ page }) => {
  const doc = "top\n\n| Việc | Ai |\n| --- | --- |\n| Một | Long |\n\nend";
  await open(page);
  await load(page, doc);
  await focus(page);
  await select(page, doc.indexOf(" | Long"));
  await page.keyboard.type(" thêm");
  await expect.poll(() => text(page)).toBe(doc.replace("Một", "Một thêm"));
  await select(page, doc.indexOf("\n\nend") + 5);
  await page.keyboard.type(" sau");
  const typed = doc.replace("Một", "Một thêm").replace("Long |", "Long | sau");
  await expect.poll(() => text(page)).toBe(typed);
  await select(page, typed.indexOf("Ai"));
  await composeWords(await page.context().newCDPSession(page), ["Tiếng", "Việt"]);
  await expect.poll(() => text(page)).toBe(typed.replace("Ai", "Tiếng ViệtAi"));
  await expect(page.locator(".md-table")).toHaveCount(2);
});
