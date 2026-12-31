// Pressing, dragging and moving around pictures: the caret goes where one pressed, however many pictures stand above.
import { type Locator, type Page, expect, test } from "@playwright/test";
import { fileURLToPath } from "node:url";
import type { ToHost, ToPage } from "../src/phone/bridge.ts";
import { PICTURE_NAME, pictureUrl } from "../src/test/sample.ts";
import type { NoteSelection } from "../src/types.ts";
import { load, open, select } from "./pages.ts";

declare global {
  interface Window {
    lastSelection?: NoteSelection;
  }
}

const PHONE = `file://${fileURLToPath(new URL("../dist/phone/note-editor.html", import.meta.url))}`;
const DRAWING = "map.excalidraw";
const WORDS = ["bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel"];

const send = (page: Page, message: ToPage) => page.evaluate((m) => window.CadenzaNoteEditor!.receive(m), message);

/** The editor as the web app has it, and the phone's page. */
const PAGES = {
  web: {
    async show(page: Page, text: string, scale = 1) {
      await open(page, "title=1");
      await page.evaluate(
        ([name, size]) => {
          document.documentElement.style.fontSize = size;
          window.noteTest!.attach(name);
        },
        [DRAWING, `${scale * 100}%`] as const,
      );
      await load(page, text);
    },
    select,
    selection: (page: Page) => page.evaluate(() => window.noteTest!.selection()),
  },
  phone: {
    async show(page: Page, text: string, scale = 1) {
      // The app's side, as far as it is needed here: it keeps the last selection it heard of.
      await page.addInitScript(() => {
        const postMessage = (json: string) => {
          const message = JSON.parse(json) as ToHost;
          if (message.type === "selection") window.lastSelection = message.selection;
        };
        window.ReactNativeWebView = { postMessage };
      });
      await page.goto(PHONE);
      await send(page, { type: "look", look: { mode: "light", scale } });
      const url = pictureUrl(PICTURE_NAME)!;
      await send(page, { type: "open", text, titleLine: true, pictures: { [PICTURE_NAME]: url, [DRAWING]: url }, caretStays: true });
    },
    select: (page: Page, from: number) => send(page, { type: "select", from, to: from }),
    selection: (page: Page) => page.evaluate(() => window.lastSelection!),
  },
};

const paragraph = (word: string) => `The ${word} stands here`;

/** A paragraph, the pictures, and paragraphs below them; with a drawing in the middle of the pictures when asked for. */
function note(pictures: number, drawing = false): string {
  const lines = Array.from({ length: pictures }, () => `![Photo](${PICTURE_NAME})`);
  if (drawing) lines.splice(Math.ceil(pictures / 2), 0, `![Map](${DRAWING})`);
  return ["Trip", paragraph("alpha"), ...lines, ...WORDS.map(paragraph)].join("\n\n");
}

const lineOf = (page: Page, word: string): Locator => page.locator(".cm-line").filter({ hasText: word });

/** Every picture in the page is loaded, and the editor had two frames to measure it. */
const drawn = (page: Page) =>
  page.evaluate(async () => {
    await Promise.all([...document.querySelectorAll<HTMLImageElement>("img.md-picture")].map((img) => img.decode()));
    await new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())));
  });

/** Brings a paragraph into the middle of the page, as a finger or a wheel does: the caret stays where it is. */
async function scrollTo(page: Page, word: string): Promise<void> {
  // Lines far below aren't in the page until it is scrolled there.
  await expect(async () => {
    if (!(await lineOf(page, word).count())) await page.locator(".cm-scroller").evaluate((el) => el.scrollBy(0, el.clientHeight / 2));
    await drawn(page);
    await expect(lineOf(page, word)).toHaveCount(1, { timeout: 1 });
  }).toPass();
  await lineOf(page, word).evaluate((el) => el.scrollIntoView({ block: "center" }));
  await drawn(page);
}

/** The middle of a word on the screen. */
const middle = (page: Page, word: string) =>
  lineOf(page, word).evaluate((el, wanted) => {
    const texts = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    while (texts.nextNode()) {
      const at = texts.currentNode.textContent!.indexOf(wanted);
      if (at < 0) continue;
      const range = document.createRange();
      range.setStart(texts.currentNode, at);
      range.setEnd(texts.currentNode, at + wanted.length);
      const { x, y, width, height } = range.getBoundingClientRect();
      return { x: x + width / 2, y: y + height / 2 };
    }
    throw Error(`${wanted} isn't drawn`);
  }, word);

const press = async (page: Page, word: string) => {
  const { x, y } = await middle(page, word);
  await page.mouse.click(x, y);
};

/** The line the caret is in, as it is drawn. */
const caretLine = (page: Page) =>
  page.evaluate(() => {
    const node = getSelection()?.focusNode;
    return (node instanceof Element ? node : node?.parentElement)?.closest(".cm-line")?.textContent;
  });

for (const [name, editor] of Object.entries(PAGES)) {
  test.describe(name, () => {
    for (const scale of [1, 2]) {
      for (const pictures of [0, 1, 2, 5, 8, 12]) {
        for (const drawing of scale === 1 ? [false, true] : [true]) {
          test(`a press under ${pictures} pictures${drawing ? " and a drawing" : ""} puts the caret there, text at ${scale * 100} %`, async ({
            page,
          }) => {
            await editor.show(page, note(pictures, drawing), scale);
            for (const word of ["alpha", "bravo", "echo", "hotel"]) {
              await scrollTo(page, word);
              await press(page, word);
              await expect.soft.poll(() => caretLine(page), `the caret after a press on ${word}`).toBe(paragraph(word));
              await page.keyboard.insertText("#");
              const typed = page.locator(".cm-line").filter({ hasText: "#" });
              await expect.soft(typed, `the letter typed at ${word}`).toHaveText([new RegExp(`^The ${word[0]}\\w*#\\w* stands here$`)]);
              // Taken back, so that the next word finds the note as it was.
              await page.keyboard.press("Backspace");
              await expect(typed).toHaveCount(0);
            }
          });
        }
      }
    }

    test("the arrow keys go over pictures line by line, down and up", async ({ page }) => {
      const text = note(3, true);
      const last = paragraph("bravo");
      const lines = text.slice(text.indexOf(paragraph("alpha")), text.indexOf(last) + last.length).split("\n");
      await editor.show(page, text);
      await scrollTo(page, "alpha");
      await press(page, "alpha");
      for (const line of lines.slice(1)) {
        await page.keyboard.press("ArrowDown");
        await expect.poll(() => caretLine(page)).toBe(line);
        await drawn(page);
      }
      for (const line of lines.reverse().slice(1)) {
        await page.keyboard.press("ArrowUp");
        await expect.poll(() => caretLine(page)).toBe(line);
        await drawn(page);
      }
    });

    for (const { way, pictures, from, to } of [
      { way: "under pictures", pictures: 2, from: "charlie", to: "echo" },
      { way: "up over pictures", pictures: 1, from: "bravo", to: "alpha" },
    ]) {
      test(`dragging ${way} selects from where it began to where it ends`, async ({ page }) => {
        const text = note(pictures, true);
        await editor.show(page, text);
        await scrollTo(page, to);
        await expect(lineOf(page, from)).toBeInViewport({ ratio: 0.9 });
        const [a, b] = [await middle(page, from), await middle(page, to)];
        await page.mouse.move(a.x, a.y);
        await page.mouse.down();
        await page.mouse.move(b.x, b.y, { steps: 8 });
        await page.mouse.up();
        // Each end is in the middle of its word, give or take a letter.
        const ends = async () => {
          const at = await editor.selection(page);
          return [from, to].map((word) => [at.from, at.to].some((end) => Math.abs(end - text.indexOf(word) - word.length / 2) <= 1.5));
        };
        await expect.poll(ends, `the ends in ${from} and ${to}`).toEqual([true, true]);
      });
    }

    test("the page scrolls to a caret under many pictures, and a letter goes in there", async ({ page }) => {
      const text = note(12, true);
      await editor.show(page, text);
      await drawn(page);
      await editor.select(page, text.length);
      await expect(lineOf(page, "hotel")).toBeInViewport({ ratio: 0.9 });
      await press(page, "hotel");
      await page.keyboard.insertText("#");
      await expect(lineOf(page, "#")).toHaveText(/^The h\w*#\w* stands here$/);
    });

    test("nothing in a note has room around it that the editor doesn't measure", async ({ page }) => {
      const kinds = [
        "# Heading",
        "## Second",
        "### Third",
        "> A quote",
        "> goes on",
        "- a list",
        "  - inside",
        "1. first",
        "- [ ] open",
        "- [x] done",
        "| A | B |",
        "| --- | --- |",
        "| 1 | 2 |",
        "```ts",
        "const a = 1;",
        "```",
        "---",
      ];
      const body = [...kinds, `![Photo](${PICTURE_NAME})`, `![Map](${DRAWING})`, "![Not here yet](upload.png)", ...kinds];
      await page.setViewportSize({ width: 390, height: 2400 });
      await editor.show(page, ["", ...body, "end"].join("\n"));
      await expect(page.locator("img.md-picture")).toHaveCount(2);
      await drawn(page);
      const gaps = await page.locator(".cm-content").evaluate((el) =>
        [...el.children].slice(1).flatMap((block, i) => {
          const room = block.getBoundingClientRect().top - el.children[i]!.getBoundingClientRect().bottom;
          return Math.abs(room) < 0.1 ? [] : [`${room} px above ${block.className} ${block.textContent}`];
        }),
      );
      expect(gaps).toEqual([]);
    });
  });
}
