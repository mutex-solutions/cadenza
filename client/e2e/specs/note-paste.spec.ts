// What other programs put on the clipboard, pasted into a note with the keys. Runs in Chromium, Firefox and WebKit.
import type { Page } from "@playwright/test";
import { canvasText, canvasTexts, writeCanvas } from "../src/canvas.ts";
import { copyFrom, pasteItems } from "../src/clipboard.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

test.use({ serviceWorkers: "block" });

const undo = (page: Page) => page.getByRole("button", { name: "Undo", exact: true }).click();

/** Opens a note with one line under its title, the caret at its end. */
async function start(page: Page): Promise<void> {
  await page.goto("/new");
  await writeCanvas(page, "Pasted\nab");
}

for (const [name, given] of [
  ["Windows", "one\r\n\r\ntwo"],
  ["old Mac", "one\r\rtwo"],
] as const) {
  test(`${name} line ends become lines, blank ones too, and one undo takes them back`, async ({ page, cadenza }) => {
    await start(page);
    await pasteItems(page, { "text/plain": given });
    const texts = () => canvasTexts(cadenza.owner.client);
    await expect.poll(texts).toEqual(["abone\n\ntwo\n"]);
    const heights = await page.locator(".cm-line").evaluateAll((all) => all.map((l) => l.getBoundingClientRect().height));
    expect(Math.min(...heights)).toBeGreaterThan(10);
    await undo(page);
    await expect.poll(texts).toEqual(["ab\n"]);
  });
}

test("a link copied with words keeps its address, and one undo takes the paste back", async ({ page, cadenza }) => {
  await start(page);
  await copyFrom(page, '<p>Not here, read <a href="https://example.com/a_(b)?c=1&d=2">here</a> now.</p><p>Bye</p>');
  await page.keyboard.press("ControlOrMeta+v");
  const texts = () => canvasTexts(cadenza.owner.client);
  await expect
    .poll(async () => (await texts())[0]?.replace(/\n+/g, "\n"))
    .toBe("abNot here, read [here](https://example.com/a_%28b%29?c=1&d=2) now.\nBye\n");
  await undo(page);
  await expect.poll(texts).toEqual(["ab\n"]);
});

test("words that are an address stay as they are, and the one they lead to is seen behind them away from the caret", async ({ page }) => {
  await start(page);
  await copyFrom(
    page,
    '<p><a href="https://y.example/login">https://x.example/login</a></p><p><a href="https://y.example/">here</a></p><p>Bye</p>',
  );
  await page.keyboard.press("ControlOrMeta+v");
  await expect(canvasText(page)).toContainText("https://x.example/login (https://y.example/login)");
  await expect(canvasText(page)).not.toContainText("https://y.example/)");
});

test("nothing of the HTML is loaded or run, and only links to the web and to mail are kept", async ({ page, cadenza }) => {
  await start(page);
  const asked: string[] = [];
  await page.route(/outside\.test/, (r) => (asked.push(r.request().url()), r.abort()));
  await pasteItems(page, {
    "text/plain": "script file mail end",
    "text/html":
      '<img src="https://outside.test/p.png" alt="Plan"><a href="javascript:alert(1)">script</a> <a href="file:///tmp/x">file</a> <a href="mailto:a@example.com">mail</a> <b>end</b>',
  });
  await expect
    .poll(async () => (await canvasTexts(cadenza.owner.client))[0]?.replace(/\n+/g, "\n"))
    .toBe("abscript file [mail](mailto:a@example.com) end\n");
  expect(asked).toEqual([]);
});

test("a small table that comes only as HTML is a table, and one undo takes it back", async ({ page, cadenza }) => {
  await start(page);
  await pasteItems(page, { "text/html": "<table><tr><td>Name</td><td>Qty</td></tr><tr><td>Tea</td><td>2</td></tr></table>" });
  const texts = () => canvasTexts(cadenza.owner.client);
  await expect.poll(texts).toEqual(["ab\n\n| Name | Qty |\n| --- | --- |\n| Tea | 2 |\n\n"]);
  await undo(page);
  await expect.poll(texts).toEqual(["ab\n"]);
});

test("code from an editor and cells from a spreadsheet go in as their plain text", async ({ page, cadenza }) => {
  await start(page);
  await pasteItems(page, {
    "text/plain": "if (a) {\n\tb[0]();\n}\n",
    "text/html":
      '<div style="font-family: monospace; white-space: pre"><div><span>if</span><span> (a) {</span></div><div>\tb[0]();</div><div>}</div></div>',
  });
  await pasteItems(page, {
    "text/plain": "Name\tQty\nTea\t2\n",
    "text/html": "<table><tr><td>Name</td><td>Qty</td></tr><tr><td>Tea</td><td>2</td></tr></table>",
  });
  await expect.poll(() => canvasTexts(cadenza.owner.client)).toEqual(["abif (a) {\n\tb[0]();\n}\nName\tQty\nTea\t2\n\n"]);
});
