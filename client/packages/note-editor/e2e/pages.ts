// What the browser tests share: opening the test page and typing through a composing keyboard, as Telex does.
import type { CDPSession, Page } from "@playwright/test";
import type { NoteTest } from "../src/test/harness.ts";

declare global {
  interface Window {
    noteTest?: NoteTest;
  }
}

/** Opens the test page; `query` is its address part, such as "title=1&vim=1". */
export async function open(page: Page, query = ""): Promise<void> {
  await page.goto(`web/harness.html?${query}`);
  await page.waitForSelector("html[data-ready]");
}

export const text = (page: Page): Promise<string> => page.evaluate(() => window.noteTest!.text());
export const load = (page: Page, value: string): Promise<void> => page.evaluate((v) => window.noteTest!.setText(v), value);
export const select = (page: Page, from: number, to = from): Promise<void> =>
  page.evaluate(([a, b]) => window.noteTest!.select(a ?? 0, b), [from, to]);
export const focus = (page: Page): Promise<void> => page.evaluate(() => window.noteTest!.focus());
export const caret = (page: Page): Promise<number> => page.evaluate(() => window.noteTest!.selection().from);
export const surface = (page: Page) => page.locator(".cm-content");
export const bytes = (value: string): string => Buffer.from(value, "utf8").toString("hex");

/** What a Telex keyboard shows while each key of a word goes in; the last one is what it commits. */
const TELEX: Record<string, string[]> = {
  Tiếng: ["T", "Ti", "Tie", "Tiê", "Tiên", "Tiêng", "Tiếng"],
  Việt: ["V", "Vi", "Vie", "Viê", "Viêt", "Việt"],
  được: ["d", "đ", "đu", "đuo", "đươ", "đươc", "được"],
};

/** Starts a word and leaves it half made, as a keyboard does between two keys. */
export async function composeHalf(cdp: CDPSession, shown: string): Promise<void> {
  await cdp.send("Input.imeSetComposition", { text: shown, selectionStart: shown.length, selectionEnd: shown.length });
}

/** Types words through composition events: every step replaces the word being composed, a space commits it. */
export async function composeWords(cdp: CDPSession, words: string[]): Promise<void> {
  for (const [i, word] of words.entries()) {
    for (const step of TELEX[word] ?? [word]) await composeHalf(cdp, step);
    await cdp.send("Input.insertText", { text: i === words.length - 1 ? word : `${word} ` });
  }
}
