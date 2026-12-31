// A keyboard on Android that replaces a word and presses Return at once, in a WebView without EditContext (Chrome
// before 126). The same input goes into a plain text field, which shows how many line breaks were asked for.
import { type CDPSession, type Page, expect, test } from "@playwright/test";
import { focus, load, open, select, surface, text } from "./pages.ts";

test.use({
  userAgent: "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36",
});

declare global {
  interface Window {
    /** Keeps the page from being drawn again until `drawAgain`, so that what comes between lands in one frame. */
    holdFrames(): void;
    drawAgain(): Promise<void>;
    inputs: string[];
  }
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    const real = window.requestAnimationFrame.bind(window);
    const cancel = window.cancelAnimationFrame.bind(window);
    let held: Map<number, FrameRequestCallback> | null = null;
    let id = 0;
    window.requestAnimationFrame = (run) => {
      if (!held) return real(run);
      held.set(--id, run);
      return id;
    };
    window.cancelAnimationFrame = (frame) => (held?.delete(frame), cancel(frame));
    window.holdFrames = () => (held = new Map());
    window.drawAgain = async () => {
      const waiting = [...(held?.values() ?? [])];
      held = null;
      for (const run of waiting) real(run);
      for (let i = 0; i < 3; i++) await new Promise(real);
    };
    window.inputs = [];
    document.addEventListener("input", (e) => window.inputs.push(`${(e as InputEvent).inputType} ${(e as InputEvent).data}`), true);
  });
});

/** Replaces `from` to `to` as a keyboard does (takes it away, puts the word in), then presses Return, in one frame. */
async function replaceAndReturn(page: Page, cdp: CDPSession, from: number, to: number, word: string, returns = 1): Promise<void> {
  await page.evaluate(() => window.holdFrames());
  await cdp.send("Input.imeSetComposition", { text: "", selectionStart: 0, selectionEnd: 0, replacementStart: from, replacementEnd: to });
  await cdp.send("Input.insertText", { text: word });
  for (let i = 0; i < returns; i++) await pressReturn(cdp);
  await page.evaluate(() => window.drawAgain());
}

/** Return as a touch keyboard sends it: no key that a page could read, only the line break. */
async function pressReturn(cdp: CDPSession): Promise<void> {
  const key = { type: "rawKeyDown", key: "Unidentified", windowsVirtualKeyCode: 229, commands: ["insertLineBreak"] } as const;
  await cdp.send("Input.dispatchKeyEvent", { ...key, commands: [...key.commands] });
}

async function returnAlone(page: Page, cdp: CDPSession): Promise<void> {
  await page.evaluate(() => window.holdFrames());
  await pressReturn(cdp);
  await page.evaluate(() => window.drawAgain());
}

test("words a keyboard replaces right before Return add no blank lines: the note is what a plain text field holds", async ({ page }) => {
  // What is typed on each line, and what the keyboard makes of it.
  const lines: [string, string?][] = [
    ["Qzipk"],
    ["Qziipk", "Qzxiipk"],
    ["Qziiipk"],
    ["Qzivpk"],
    ["Qzvpk", "Qzivpk"],
    ["Qzvipk", "Qzxvipk"],
    ["Qzviipk"],
  ];
  const cdp = await page.context().newCDPSession(page);
  const write = async (): Promise<string[]> => {
    await page.evaluate(() => (window.inputs = []));
    let at = 0;
    for (const [typed, better] of lines) {
      for (const letter of typed) await cdp.send("Input.insertText", { text: letter });
      if (better) await replaceAndReturn(page, cdp, at, at + typed.length, better);
      else await returnAlone(page, cdp);
      at += (better ?? typed).length + 1;
    }
    return page.evaluate(() => window.inputs);
  };
  await open(page, "title=1");
  await load(page, "\n");
  await focus(page);
  const inputs = await write();
  const note = await text(page);

  await page.evaluate(() => {
    const field = document.createElement("textarea");
    document.body.replaceChildren(field);
    field.value = "\n";
    field.focus();
    field.setSelectionRange(0, 0);
  });
  expect(await write(), "both got the same input").toEqual(inputs);
  const field = await page.locator("textarea").inputValue();
  expect(field).toBe(`${lines.map(([typed, better]) => better ?? typed).join("\n")}\n\n`);
  expect(note).toBe(field);
});

for (const [name, doc, from, to, word, want] of [
  ["at the end of the note", "top\nteh", 4, 7, "the", "top\nthe\n|"],
  ["in the title", "teh\n", 0, 3, "the", "the\n|\n"],
  ["with a shorter word", "top\nthee\nend", 4, 8, "the", "top\nthe\n|\nend"],
  ["before more words", "top\nteh cat\n", 4, 7, "the", "top\nthe\n| cat\n"],
  ["in a checklist", "top\n- [ ] teh\nend", 10, 13, "the", "top\n- [ ] the\n- [ ] |\nend"],
  ["in a numbered list, with a shorter word", "top\n1. thee\nend", 7, 11, "the", "top\n1. the\n2. |\nend"],
  ["in a list with Windows line ends", "top\r\n- teh\r\nend", 7, 10, "the", "top\r\n- the\n- |\r\nend"],
  ["in code", "top\n```\n- teh\n```", 10, 13, "the", "top\n```\n- the\n|\n```"],
] as const) {
  test(`a word replaced right before Return, ${name}, gives one new line, and one Undo takes both back`, async ({ page }) => {
    const cdp = await page.context().newCDPSession(page);
    await open(page, "title=1");
    await load(page, doc);
    await focus(page);
    await select(page, to);
    await page.evaluate(() => window.drawAgain());
    await replaceAndReturn(page, cdp, from, to, word);
    const at = await page.evaluate(() => window.noteTest!.selection().from);
    const now = await text(page);
    expect(`${now.slice(0, at)}|${now.slice(at)}`).toBe(want);
    await page.evaluate(() => window.noteTest!.undo());
    expect(await text(page)).toBe(doc);
    await page.evaluate(() => window.noteTest!.redo());
    expect(await text(page)).toBe(want.replace("|", ""));
  });
}

test("two Returns after a replaced word give two new lines", async ({ page }) => {
  const cdp = await page.context().newCDPSession(page);
  await open(page);
  for (const [doc, want] of [
    ["top\nteh", "top\nthe\n\n"],
    ["top\nteh cat", "top\nthe\n\n cat"],
  ] as const) {
    await load(page, doc);
    await focus(page);
    await select(page, 7);
    await page.evaluate(() => window.drawAgain());
    await replaceAndReturn(page, cdp, 4, 7, "the", 2);
    expect(await text(page)).toBe(want);
  }
});

test("Return without a replaced word gives one new line in text, a list and code", async ({ page }) => {
  const cdp = await page.context().newCDPSession(page);
  await open(page, "title=1");
  for (const [doc, at, want] of [
    ["top\nthe\nend", 7, "top\nthe\n\nend"],
    ["top\n- [ ] the\nend", 13, "top\n- [ ] the\n- [ ] \nend"],
    ["top\n- [ ] \nend", 10, "top\n\nend"],
    ["top\n```\n- the\n```", 13, "top\n```\n- the\n\n```"],
  ] as const) {
    await load(page, doc);
    await focus(page);
    await select(page, at);
    // CodeMirror leaves a Return to the page for 50 ms after a change of its own.
    await page.evaluate(() => window.drawAgain());
    await returnAlone(page, cdp);
    expect(await text(page)).toBe(want);
    await page.evaluate(() => window.noteTest!.undo());
    expect(await text(page)).toBe(doc);
  }
});

for (const [name, chrome, editContext] of [
  ["without EditContext", 124, false],
  ["with EditContext", 140, true],
] as const) {
  test.describe(name, () => {
    test.use({
      userAgent: `Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/${chrome}.0.0.0 Mobile Safari/537.36`,
    });

    test("text that ends with a line break goes in as it is, also in a list and after an earlier Return", async ({ page }) => {
      const cdp = await page.context().newCDPSession(page);
      await open(page, "title=1");
      await load(page, "top\n- one\nend");
      await focus(page);
      await select(page, 9);
      await page.evaluate(() => window.drawAgain());
      expect(await surface(page).evaluate((el) => !!(el as HTMLElement & { editContext?: object | null }).editContext)).toBe(editContext);
      await returnAlone(page, cdp);
      expect(await text(page)).toBe("top\n- one\n- \nend");
      await cdp.send("Input.insertText", { text: "two\n" });
      await page.evaluate(() => window.drawAgain());
      expect(await text(page)).toBe("top\n- one\n- two\n\nend");
    });
  });
}
