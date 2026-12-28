// The phone's page, opened from its file as the app's WebView opens it: it needs no network and can reach
// none, and the app's copy of the text follows it through the messages alone.
import { type Page, expect, test } from "@playwright/test";
import { fileURLToPath } from "node:url";
import { TextCopy, type ToHost, type ToPage } from "../src/phone/bridge.ts";
import { PICTURE_NAME, pictureUrl } from "../src/test/sample.ts";

const FILE = `file://${fileURLToPath(new URL("../dist/phone/note-editor.html", import.meta.url))}`;

/** The app's side: every message the page posted, and the copy of the text they add up to. */
async function app(page: Page): Promise<{ got: ToHost[]; copy: TextCopy; send: (message: ToPage) => Promise<void>; requests: string[] }> {
  const got: ToHost[] = [];
  const copy = new TextCopy();
  const requests: string[] = [];
  page.on("request", (request) => requests.push(request.url()));
  await page.exposeFunction("toHost", (json: string) => {
    const message = JSON.parse(json) as ToHost;
    got.push(message);
    if (message.type === "text" || message.type === "change") expect(copy.take(message), "no message was lost").toBe(true);
  });
  await page.addInitScript(() => {
    (window as unknown as { ReactNativeWebView: unknown }).ReactNativeWebView = {
      postMessage: (m: string) => (window as unknown as { toHost(m: string): void }).toHost(m),
    };
  });
  await page.context().setOffline(true);
  await page.goto(FILE);
  await expect.poll(() => got[0]).toEqual({ type: "ready" });
  const send = (message: ToPage) => page.evaluate((m) => window.CadenzaNoteEditor!.receive(m), message);
  return { got, copy, send, requests };
}

const last = <T extends ToHost["type"]>(got: ToHost[], type: T) =>
  got.filter((m) => m.type === type).at(-1) as Extract<ToHost, { type: T }> | undefined;

test("the page loads from its one file with the network off, and asks for nothing else", async ({ page }) => {
  const { got, send, requests, copy } = await app(page);
  await send({ type: "open", text: "Launch\n- [ ] one", titleLine: true });
  // A screen reader says the page's title.
  await expect(page).toHaveTitle("Note");
  await expect(page.getByRole("textbox", { name: "Note text" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "one" })).toBeVisible();
  await send({ type: "do", action: "find" });
  await expect(page.getByRole("textbox", { name: "Find" })).toBeVisible();
  await send({ type: "vim", on: true });
  await expect.poll(() => last(got, "vimMode")).toEqual({ type: "vimMode", mode: "normal" });
  expect(copy.text).toBe("Launch\n- [ ] one");
  expect(requests).toEqual([FILE]);
});

test("the text is as large as the app says, also past three times, as an iPhone's largest asks", async ({ page }) => {
  const { send } = await app(page);
  const size = () => page.evaluate(() => document.documentElement.style.fontSize);
  for (const [scale, want] of [
    [1, "100%"],
    [3.1, "310%"],
  ] as const) {
    await send({ type: "look", look: { mode: "light", scale } });
    expect(await size()).toBe(want);
  }
});

test("at twice the text size the words of an empty page stand under each other, and a box to tick grows", async ({ page }) => {
  const { send } = await app(page);
  // Narrow enough for a title of two lines: it grows less than the text.
  await page.setViewportSize({ width: 260, height: 844 });
  await send({ type: "look", look: { mode: "light", scale: 2 } });
  await send({ type: "open", text: "\n", titleLine: true });
  const [title, body] = [page.locator(".cm-line").first(), page.locator(".cm-line").nth(1)];
  await expect(body).toHaveClass(/md-empty/);
  // "Untitled note" takes two lines of 48 px here.
  expect((await title.boundingBox())!.height).toBeGreaterThan(96);
  // The caret's place is before the words, not after them.
  const caret = () => page.evaluate(() => getSelection()!.getRangeAt(0).getBoundingClientRect().top);
  await send({ type: "do", action: "focus" });
  expect(await caret()).toBeLessThan((await title.boundingBox())!.y + 48);
  await send({ type: "open", text: "List\n- [ ] one", titleLine: true });
  expect((await page.getByRole("checkbox", { name: "one" }).boundingBox())!.width).toBeGreaterThan(34);
});

test("the page can reach nothing outside itself", async ({ page }) => {
  await app(page);
  const policy = await page.locator('meta[http-equiv="Content-Security-Policy"]').getAttribute("content");
  expect(policy).toContain("default-src 'none'");
  expect(policy).not.toMatch(/https?:|file:|content:|\*|unsafe-eval|connect-src/);
  expect(policy).toMatch(/script-src 'sha256-[A-Za-z0-9+/=]+'(;|$)/);
  await page.context().setOffline(false);
  const blocked = await page.evaluate(async () => {
    const tries = {
      fetch: await fetch("http://127.0.0.1:9/x").then(
        () => "loaded",
        () => "blocked",
      ),
      picture: await new Promise<string>((done) => {
        const img = new Image();
        img.onload = () => done("loaded");
        img.onerror = () => done("blocked");
        img.src = "http://127.0.0.1:9/x.png";
      }),
      script: await new Promise<string>((done) => {
        const s = document.createElement("script");
        s.textContent = "window.ran = true";
        document.head.append(s);
        done((window as unknown as { ran?: boolean }).ran ? "loaded" : "blocked");
      }),
    };
    return tries;
  });
  expect(blocked).toEqual({ fetch: "blocked", picture: "blocked", script: "blocked" });
});

test("the app's copy follows typing, a tick and undo, change by change", async ({ page }) => {
  const { got, copy, send } = await app(page);
  await send({ type: "open", text: "# Sổ tay\r\n\r\n- [ ] một" });
  await send({ type: "do", action: "focus" });
  await send({ type: "select", from: 21 });
  await page.keyboard.type(" và hai");
  await page.keyboard.press("Enter");
  // Chrome on Android takes a Return a moment later, and drops it when more keys come within a few milliseconds.
  await expect.poll(() => copy.text).toContain("hai\n- [ ] ");
  await page.keyboard.type("ba 👍");
  await send({ type: "select", from: 14 });
  await send({ type: "do", action: "tick" });
  const want = "# Sổ tay\r\n\r\n- [x] một và hai\n- [ ] ba 👍";
  await expect.poll(() => copy.text).toBe(want);
  expect(last(got, "selection")?.selection).toMatchObject({ task: "done" });
  expect(last(got, "change")).toMatchObject({ fromVersion: false, composing: false, length: want.length });
  await send({ type: "do", action: "undo" });
  await expect.poll(() => copy.text).toBe(want.replace("[x]", "[ ]"));
  await send({ type: "text" });
  await expect.poll(() => last(got, "text")).toEqual({ type: "text", count: copy.count, text: copy.text });
  expect(copy.count).toBe(got.filter((m) => m.type === "change").length);
});

test("another version is applied only when it was made from the text the page still has", async ({ page }) => {
  const { got, copy, send } = await app(page);
  await send({ type: "open", text: "one\ntwo" });
  await send({ type: "do", action: "focus" });
  await send({ type: "select", from: 7 });
  await page.keyboard.type("!");
  await expect.poll(() => copy.text).toBe("one\ntwo!");
  await send({ type: "apply", id: 1, text: "ONE\ntwo", count: 0 });
  await expect.poll(() => last(got, "applied")).toEqual({ type: "applied", id: 1, applied: false });
  expect(copy.text).toBe("one\ntwo!");
  await send({ type: "apply", id: 2, text: "ONE\ntwo!", count: copy.count });
  await expect.poll(() => last(got, "applied")).toEqual({ type: "applied", id: 2, applied: true });
  await expect.poll(() => copy.text).toBe("ONE\ntwo!");
  expect(last(got, "change")).toMatchObject({ fromVersion: true });
  await page.keyboard.type("?");
  await expect.poll(() => copy.text).toBe("ONE\ntwo!?");
});

test("a version made for the note before never comes into the one opened after it", async ({ page }) => {
  const { got, copy, send } = await app(page);
  await send({ type: "open", text: "A" });
  await send({ type: "insert", text: "a" });
  await expect.poll(() => copy.count).toBe(1);
  await send({ type: "open", text: "B" });
  await send({ type: "insert", text: "b" });
  await expect.poll(() => copy.text).toBe("bB");
  // Made from a text of A, and B has seen just as many changes.
  for (const count of [0, 1]) {
    await send({ type: "apply", id: count, text: "A, updated", count });
    await expect.poll(() => last(got, "applied")).toEqual({ type: "applied", id: count, applied: false });
  }
  expect(copy.text).toBe("bB");
  await send({ type: "apply", id: 9, text: "B, updated", count: copy.count });
  await expect.poll(() => copy.text).toBe("B, updated");
});

test("the pictures of the note before are not drawn in the one opened after it", async ({ page }) => {
  const { copy, send } = await app(page);
  const urls = { "plan.png": pictureUrl(PICTURE_NAME)! };
  const pictures = page.locator("img.md-picture");
  await send({ type: "pictures", urls });
  await send({ type: "open", text: "A\n![plan](plan.png)" });
  await expect(pictures).toHaveCount(1);
  await send({ type: "open", text: "B\n![other](plan.png)" });
  await expect.poll(() => copy.text).toBe("B\n![other](plan.png)");
  await expect(pictures).toHaveCount(0);
  await send({ type: "open", text: "C\n![third](plan.png)", pictures: urls });
  await expect(page.getByRole("img", { name: "third" })).toHaveCount(1);
});

test("a message without its text leaves the open note alone", async ({ page }) => {
  const { got, copy, send } = await app(page);
  await send({ type: "open", text: "mine" });
  await send({ type: "open" } as unknown as ToPage);
  await send({ type: "text" });
  await expect.poll(() => got.filter((m) => m.type === "text").length).toBe(2);
  expect(copy.text).toBe("mine");
});

test("the look, the pictures and the switches come from the app", async ({ page }) => {
  const { got, send } = await app(page);
  await send({ type: "look", look: { mode: "dark", scheme: "dracula", scale: 1.125 } });
  await send({ type: "pictures", urls: { [PICTURE_NAME]: pictureUrl(PICTURE_NAME)! } });
  await send({ type: "open", text: `top\n![Sơ đồ](${PICTURE_NAME})\n![no](other.png)\n` });
  const html = page.locator("html");
  await expect(html).toHaveAttribute("data-mode", "dark");
  await expect(html).toHaveAttribute("data-scheme", "dracula");
  expect(await html.evaluate((el) => getComputedStyle(el).fontSize)).toBe("18px");
  expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe("rgb(33, 34, 44)");
  await expect(page.locator("img.md-picture")).toHaveCount(1);
  await send({ type: "look", look: { mode: "light", scheme: 'x"><script>' } });
  await expect(html).not.toHaveAttribute("data-scheme", /./);
  await send({ type: "picture", name: "new one.png", description: "Ảnh" });
  await send({ type: "pictures", urls: { "new one.png": pictureUrl(PICTURE_NAME)! } });
  await expect(page.locator('img.md-picture[alt="Ảnh"]')).toHaveCount(1);
  await send({ type: "readOnly", on: true });
  await expect(page.getByRole("textbox", { name: "Note text" })).toHaveAttribute("aria-readonly", "true");
  await send({ type: "vim", on: true });
  await expect.poll(() => last(got, "vimMode")).toEqual({ type: "vimMode", mode: "normal" });
  // Anything that is not one of the app's messages is ignored.
  await page.evaluate(() => window.CadenzaNoteEditor!.receive({ type: "eval", code: "document.body.remove()" }));
  await expect(page.locator(".cm-editor")).toBeVisible();
});
