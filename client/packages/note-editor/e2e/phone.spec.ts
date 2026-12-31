// The phone's page, opened from its file as the app's WebView opens it: it needs no network and can reach
// none, and the app's copy of the text follows it through the messages alone.
import { type Page, expect, test } from "@playwright/test";
import { readFileSync } from "node:fs";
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

test("Find leaves room for the text beside a keyboard with large text, and every control can be reached inside its panel", async ({
  page,
}) => {
  const { send, copy } = await app(page);
  // What is left of an iPhone's screen above its keyboard. The app keeps the page itself from scrolling.
  await page.setViewportSize({ width: 390, height: 312 });
  await send({ type: "look", look: { mode: "light", scale: 2 } });
  const lines = Array.from({ length: 40 }, (_, i) => `Line ${i} has a ${i % 13 === 12 ? "whale" : "boat"}`);
  await send({ type: "open", text: lines.join("\n"), titleLine: true });
  await send({ type: "do", action: "find" });
  const panel = page.locator(".cm-search");
  const field = page.getByRole("textbox", { name: "Find" });
  await expect(field).toBeFocused();
  const text = (await page.locator(".cm-scroller").boundingBox())!;
  expect(text.height).toBeGreaterThanOrEqual(140);
  expect(text.y + text.height).toBeLessThanOrEqual(312);

  /** Moves only the panel, as a finger does, and presses where the control then stands. */
  const press = async (name: string) => {
    const at = await panel.evaluate((el, wanted) => {
      const control = el.querySelector(`[name=${wanted}]`)!;
      const [box, room] = [control.getBoundingClientRect(), el.getBoundingClientRect()];
      if (wanted !== "close") el.scrollTop += box.top + box.height / 2 - (room.top + room.height / 2);
      const now = control.getBoundingClientRect();
      const [x, y] = [now.left + now.width / 2, now.top + now.height / 2];
      return { x, y, hit: document.elementFromPoint(x, y) === control };
    }, name);
    expect(at.hit, `${name} is not under its own place`).toBe(true);
    await page.mouse.click(at.x, at.y);
  };
  const match = page.locator(".cm-searchMatch-selected");
  const inSight = async () => {
    const [box, room] = [(await match.boundingBox())!, (await page.locator(".cm-scroller").boundingBox())!];
    return box.y >= room.y && box.y + box.height <= Math.min(room.y + room.height, 312);
  };
  await field.pressSequentially("whale");
  for (const name of ["next", "next", "prev"]) {
    await press(name);
    await expect.poll(inSight).toBe(true);
  }
  await press("case");
  await press("replace");
  await page.locator(".cm-search [name=replace].cm-textfield").fill("seal");
  await press("replaceAll");
  await expect.poll(() => copy.text.match(/seal/g)?.length).toBe(3);
  expect(copy.text).not.toContain("whale");
  expect(await page.evaluate(() => scrollY)).toBe(0);
  await press("close");
  await expect(panel).toHaveCount(0);
});

test("with the usual text size Find shows all its controls at once beside a keyboard", async ({ page }) => {
  const { send } = await app(page);
  await page.setViewportSize({ width: 390, height: 312 });
  await send({ type: "open", text: "One boat", titleLine: true });
  await send({ type: "do", action: "find" });
  const sizes = await page.locator(".cm-search").evaluate((el) => [el.scrollHeight, el.clientHeight]);
  expect(sizes[0]).toBe(sizes[1]);
});

test("on a phone on its side Find shows a whole row and leaves half of the low page to the text", async ({ page }) => {
  const { send } = await app(page);
  await page.setViewportSize({ width: 750, height: 70 });
  await send({ type: "look", look: { mode: "light", scale: 2 } });
  await send({ type: "open", text: "One boat", titleLine: true });
  await send({ type: "do", action: "find" });
  const panel = (await page.locator(".cm-panels-top").boundingBox())!;
  expect(panel.height).toBeLessThanOrEqual(35);
  for (const name of ["search", "next", "prev", "close"]) {
    const box = (await page.locator(`.cm-search [name=${name}]`).boundingBox())!;
    expect(box.y).toBeGreaterThanOrEqual(panel.y);
    expect(box.y + box.height).toBeLessThanOrEqual(panel.y + panel.height);
  }
});

test("the match stays in sight when the keyboard leaves and the page grows, or comes back", async ({ page }) => {
  const { send } = await app(page);
  await page.setViewportSize({ width: 750, height: 70 });
  await send({ type: "look", look: { mode: "light", scale: 2 } });
  const lines = Array.from({ length: 40 }, (_, i) => (i % 13 === 12 ? "a whale" : "a boat"));
  await send({ type: "open", text: lines.join("\n"), titleLine: true });
  await send({ type: "do", action: "find" });
  await page.getByRole("textbox", { name: "Find" }).pressSequentially("whale");
  await page.keyboard.press("Enter");
  const match = page.locator(".cm-searchMatch-selected");
  await expect(match).toHaveCount(1);
  for (const [width, height] of [
    [750, 210],
    [390, 312],
    [750, 210],
  ] as const) {
    await page.setViewportSize({ width, height });
    await expect
      .poll(async () => {
        const [box, room] = [(await match.boundingBox())!, (await page.locator(".cm-scroller").boundingBox())!];
        return box.y >= room.y && box.y + box.height <= room.y + room.height;
      })
      .toBe(true);
  }
});

for (const height of [173, 105]) {
  const fits = height === 173;
  test(`the first Next after the phone was turned shows ${fits ? "the whole match" : "the top of a tall match"}`, async ({ page }) => {
    const { send, copy } = await app(page);
    const data = readFileSync(new URL("../../../apps/mobile/assets/fonts/Geist_400Regular.ttf", import.meta.url), "base64");
    await send({ type: "fonts", fonts: [{ family: "Geist", weight: 400, data }] });
    expect(await page.evaluate(async () => (await document.fonts.load('16px "Geist Variable"')).length)).toBeGreaterThan(0);
    await page.setViewportSize({ width: 402, height: 481 });
    await send({ type: "look", look: { mode: "light", scale: 1 } });
    await send({ type: "open", text: "", titleLine: true });
    await page.locator(".cm-content").click();
    const lines = Array.from({ length: 16 }, (_, i) => ([3, 9, 14].includes(i) ? "a whale swims" : "blue boats"));
    const text = ["Bay", ...lines].join("\n");
    // Send the lines together: Android Chrome can drop Return when the next letter follows at once.
    await page.keyboard.insertText(text);
    await expect.poll(() => copy.text).toBe(text);
    /** The page has drawn itself at its new size and measured its lines, as it has long before a finger is there. */
    const drawn = () =>
      page.evaluate(async () => {
        for (let i = 0; i < 10; i++) await new Promise(requestAnimationFrame);
      });
    // The largest text: upright each of these lines takes two rows, on its side one.
    await send({ type: "look", look: { mode: "light", scale: 3.57 } });
    await drawn();
    await send({ type: "do", action: "find" });
    await expect(page.getByRole("textbox", { name: "Find" })).toBeFocused();
    await page.setViewportSize({ width: 402, height: 248 });
    await drawn();
    await page.setViewportSize({ width: 750, height: 33 });
    await drawn();
    await page.keyboard.type("whale");
    await page.setViewportSize({ width: 750, height });
    await drawn();
    await page.locator(".cm-search [name=next]").evaluate((el: HTMLButtonElement) => el.click());
    await expect
      .poll(() =>
        page.evaluate(() => {
          const box = document.querySelector(".cm-searchMatch-selected")?.getBoundingClientRect();
          const room = document.querySelector(".cm-scroller")!.getBoundingClientRect();
          if (!box) return null;
          return {
            fits: box.height <= room.height,
            whole: box.top >= room.top - 1 && box.bottom <= room.bottom + 1,
            atTop: Math.abs(box.top - room.top) <= 1,
            scrollY,
          };
        }),
      )
      .toMatchObject(fits ? { fits, whole: true, scrollY: 0 } : { fits, atTop: true, scrollY: 0 });
  });
}

/** Longer than the page takes to settle after its size changed. */
const settled = (page: Page) => page.evaluate(() => new Promise((done) => setTimeout(done, 300)));

/** Thirty lines with the caret at the end of the last one, where a small tablet held upright shows it above its keyboard. */
async function written(page: Page, caretStays?: boolean) {
  const { send, copy } = await app(page);
  await page.setViewportSize({ width: 756, height: 634 });
  const text = ["Cedar voyage", ...Array.from({ length: 30 }, (_, i) => `${i + 1} boat`)].join("\n");
  await send({ type: "open", text, titleLine: true, caretStays });
  await page.locator(".cm-content").focus();
  await send({ type: "select", from: text.length, to: text.length });
  /** Whether the whole row of the caret is inside the page. */
  const inSight = () =>
    page.evaluate(() => {
      const row = [...document.querySelectorAll(".cm-line")].at(-1)?.getBoundingClientRect();
      const room = document.querySelector(".cm-scroller")!.getBoundingClientRect();
      return !!row && row.top >= room.top && row.bottom <= room.bottom;
    });
  await expect.poll(inSight).toBe(true);
  await settled(page);
  return { copy, text, inSight };
}

test("the row of the caret stays in sight when the page is turned or a keyboard makes it lower, also in a half-written word", async ({
  page,
}) => {
  const { copy, text, inSight } = await written(page, true);
  const turns = [
    [1158, 144],
    [756, 634],
    [1158, 144],
    [1158, 80],
  ] as const;
  for (const [width, height] of turns) {
    await page.setViewportSize({ width, height });
    await expect.poll(inSight).toBe(true);
  }
  await page.setViewportSize({ width: 756, height: 634 });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Input.imeSetComposition", { text: " pi", selectionStart: 3, selectionEnd: 3 });
  await page.setViewportSize({ width: 1158, height: 144 });
  await expect.poll(inSight).toBe(true);
  await cdp.send("Input.insertText", { text: " pier" });
  await expect.poll(() => copy.text).toBe(`${text} pier`);
});

test("a page that isn't asked to keep the caret in sight scrolls nothing after a turn", async ({ page }) => {
  const { inSight } = await written(page);
  await page.setViewportSize({ width: 1158, height: 144 });
  await settled(page);
  expect(await inSight()).toBe(false);
});

test("somebody who scrolled away from the caret to read stays there when the page changes its size", async ({ page }) => {
  await written(page, true);
  const scroller = page.locator(".cm-scroller");
  const top = () => scroller.evaluate((el) => el.scrollTop);
  await scroller.evaluate((el) => (el.scrollTop = 0));
  await settled(page);
  await page.setViewportSize({ width: 1158, height: 144 });
  await settled(page);
  expect(await top()).toBe(0);
  // The keyboard goes away: the page only grows.
  await page.setViewportSize({ width: 1158, height: 634 });
  await settled(page);
  expect(await top()).toBe(0);
});
