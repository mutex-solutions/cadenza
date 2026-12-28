// Long code, words without spaces, right-to-left text and odd diagrams stay readable and inside their boxes.
import type { Locator, Page } from "@playwright/test";
import { jsCall, type HostPost } from "../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml } from "../../apps/mobile/src/lib/hostHtml.ts";
import { canvasText, makeCanvas } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";
import type { Seeded } from "../src/seed.ts";

const LONG_WORD = "w".repeat(200);
const LONG_CODE = "```\n" + "const value = 1; ".repeat(40) + "\n```";
const ARABIC = "التقرير النهائي (نسخة 2): 95% done";
const PHONE = { width: 390, height: 844 };

const pageOverflow = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
const overflow = (el: Locator) => el.evaluate((e) => e.scrollWidth - e.clientWidth);

/** How far the text's first letter is to the right of its last one; positive when it reads from the right. */
const readsFromRight = (el: Locator) =>
  el.evaluate((e) => {
    const walk = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
    const texts: Text[] = [];
    while (walk.nextNode()) if (walk.currentNode.textContent!.trim()) texts.push(walk.currentNode as Text);
    const at = (t: Text, i: number) => {
      const r = document.createRange();
      r.setStart(t, i);
      r.setEnd(t, i + 1);
      return r.getBoundingClientRect().left;
    };
    const last = texts.at(-1)!;
    return at(texts[0]!, 0) - at(last, last.data.trimEnd().length - 1);
  });

test("a long line of code in a canvas scrolls in its own box", async ({ cadenza, page }) => {
  await page.setViewportSize(PHONE);
  await page.goto(`/a/${await makeCanvas(cadenza.owner.client, "Long code", LONG_CODE)}`);
  const code = page.locator(".post-summary pre");
  await expect(code).toBeVisible();
  expect(await pageOverflow(page)).toBe(0);
  expect(await overflow(code)).toBeGreaterThan(0);
});

test("a long line of code scrolls in its own box in the phone's viewer", async ({ cadenza, page }) => {
  await page.setViewportSize(PHONE);
  const { client } = cadenza.owner;
  const canvas = await makeCanvas(client, "Long code on the phone", LONG_CODE);
  const post = await cadenza.seed.post("long-code", {
    session: "s1",
    title: "Long code in a template",
    template: "progress",
    data: { summary: LONG_CODE },
  });
  const posts: HostPost[] = [];
  for (const id of [canvas, post]) posts.push(...((await client.call("thread-view", { params: { id } })).posts as HostPost[]));
  const url = `${cadenza.server.url}/difficult-text-phone`;
  const body = buildHostHtml({ serverUrl: cadenza.server.url, theme: "dark", key: "text-test", nonce: "n1" });
  await page.route(url, (route) => route.fulfill({ contentType: "text/html", body }));
  await page.goto(url);
  await page.evaluate(jsCall("render", posts));
  await expect(page.locator("pre")).toHaveCount(2);
  expect(await pageOverflow(page)).toBe(0);
  for (const code of await page.locator("pre").all()) expect(await overflow(code)).toBeGreaterThan(0);
});

test("a long address in a canvas wraps in the phone's viewer, and a quote has its line", async ({ cadenza, page }) => {
  await page.setViewportSize(PHONE);
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Long address on the phone", `See https://example.com/${LONG_WORD}\n\n> A quote`);
  const { posts } = (await client.call("thread-view", { params: { id } })) as { posts: HostPost[] };
  const url = `${cadenza.server.url}/long-address-phone`;
  const body = buildHostHtml({ serverUrl: cadenza.server.url, theme: "light", key: "address-test", nonce: "n1" });
  await page.route(url, (route) => route.fulfill({ contentType: "text/html", body }));
  await page.goto(url);
  await page.evaluate(jsCall("render", posts));
  const text = page.locator(".cz-host-summary");
  await expect(text.locator("blockquote")).toBeVisible();
  expect(await overflow(text)).toBeLessThanOrEqual(0);
  expect(await pageOverflow(page)).toBe(0);
  await expect(text.locator("blockquote")).toHaveCSS("border-left-width", "3px");
});

test("the tick boxes of a canvas stand at the edge of its text, on the web and in the phone's viewer", async ({ cadenza, page }) => {
  await page.setViewportSize(PHONE);
  const { client } = cadenza.owner;
  const id = await makeCanvas(client, "Ticks", "First line\n\n- [x] Done\n- [ ] Open");
  const inset = async (text: Locator) => {
    const box = await text.locator("input").first().boundingBox();
    return box!.x - (await text.locator("p").first().boundingBox())!.x;
  };
  // The phone first: the web app's service worker answers every address once it runs.
  const { posts } = (await client.call("thread-view", { params: { id } })) as { posts: HostPost[] };
  const url = `${cadenza.server.url}/ticks-phone`;
  const body = buildHostHtml({ serverUrl: cadenza.server.url, theme: "light", key: "ticks-test", nonce: "n1" });
  await page.route(url, (route) => route.fulfill({ contentType: "text/html", body }));
  await page.goto(url);
  await page.evaluate(jsCall("render", posts));
  await expect(page.locator(".cz-host-summary input")).toHaveCount(2);
  expect(Math.abs(await inset(page.locator(".cz-host-summary")))).toBeLessThanOrEqual(1);
  await page.goto(`/a/${id}`);
  await expect(page.locator(".post-summary input")).toHaveCount(2);
  expect(Math.abs(await inset(page.locator(".post-summary")))).toBeLessThanOrEqual(1);
});

test("a choice without spaces wraps before and after it is the answer", async ({ cadenza, page }) => {
  const id = await cadenza.seed.post("long-choice", {
    session: "s1",
    title: "Long choice",
    template: "progress",
    ask: { text: "Which one?", choices: [LONG_WORD, "Neither"] },
  });
  const question = cadenza.seed.questions["long-choice"];
  await page.goto(`/a/${id}`);
  const open = page.locator(`#ask-${question}`);
  await expect(open.getByRole("radio", { name: LONG_WORD })).toBeVisible();
  expect(await pageOverflow(page)).toBe(0);
  await open.getByRole("radio", { name: LONG_WORD }).click();
  await open.getByRole("button", { name: "Send" }).click();
  await expect(page.locator(`#answered-${question}`)).toContainText(LONG_WORD);
  expect(await pageOverflow(page)).toBe(0);
});

test("headline numbers and their labels stay in their own box", async ({ cadenza, page }) => {
  await page.setViewportSize(PHONE);
  const metrics = [
    { label: LONG_WORD, value: 12_345_678_901_234 },
    { label: "Orders", value: LONG_WORD },
  ];
  await page.goto(
    `/a/${await cadenza.seed.post("long-metrics", { session: "s1", title: "Long numbers", template: "data-report", data: { headline: metrics } })}`,
  );
  const boxes = page.locator(".cz-metric");
  await expect(boxes).toHaveCount(2);
  for (const box of await boxes.all()) expect(await overflow(box)).toBeLessThanOrEqual(0);
});

test("Arabic titles, paragraphs and list items read from the right, English ones from the left", async ({ cadenza, page }) => {
  const body = `${ARABIC}\n\n- ${ARABIC}\n\nEnglish words end here: 95%.`;
  await page.goto(`/a/${await makeCanvas(cadenza.owner.client, ARABIC, body)}`);
  const text = page.locator(".post-summary");
  await expect(text).toBeVisible();
  for (const el of [page.getByRole("heading", { level: 1 }), text.locator("p").first(), text.locator("li")])
    expect(await readsFromRight(el)).toBeGreaterThan(0);
  const arabic = text.locator("p").first();
  const gap = await arabic.evaluate((el) => {
    const r = document.createRange();
    r.selectNodeContents(el);
    return el.getBoundingClientRect().right - r.getBoundingClientRect().right;
  });
  expect(gap, "the paragraph starts at the right edge").toBeLessThan(2);
  expect(await readsFromRight(text.locator("p").last())).toBeLessThan(0);
});

test("Arabic reads from the right while you write it", async ({ page }) => {
  await page.goto("/new");
  await canvasText(page).click();
  await page.keyboard.insertText(`${ARABIC}\n\n${ARABIC}\n\nLatin words stay on the left.`);
  const lines = canvasText(page).locator(".cm-line");
  const arabic = lines.filter({ hasText: "التقرير" });
  await expect(arabic).toHaveCount(2);
  for (const line of await arabic.all()) {
    expect(await readsFromRight(line)).toBeGreaterThan(0);
    const gap = await line.evaluate((el) => {
      const r = document.createRange();
      r.selectNodeContents(el);
      return el.getBoundingClientRect().right - r.getBoundingClientRect().right;
    });
    expect(gap, "the line starts at the right edge").toBeLessThan(2);
  }
  expect(await readsFromRight(lines.filter({ hasText: "Latin" }))).toBeLessThan(0);
});

const diagram = (seed: Seeded, key: string, mermaid: string) =>
  seed.post(key, { session: "s1", title: key, template: "plan", data: { diagram: { mermaid } } });

test("a diagram with a mistake shows its source and nothing else", async ({ cadenza, page }) => {
  await page.goto(`/a/${await diagram(cadenza.seed, "broken-diagram", "graph TD; A--")}`);
  await expect(page.getByText("Couldn't draw the diagram; showing its source.")).toBeVisible();
  await expect(page.getByText("Syntax error in text")).toHaveCount(0);
});

test("a picture in a diagram's label is never asked for", async ({ cadenza, page }) => {
  const asked: string[] = [];
  page.on("request", (r) => {
    if (r.url().includes("label-picture")) asked.push(r.url());
  });
  const source = `%%{init: {"dompurifyConfig": {}}}%%\ngraph TD; A["Start <img src=label-picture.png>"]-->B`;
  await page.goto(`/a/${await diagram(cadenza.seed, "picture-diagram", source)}`);
  await expect(page.locator(".cz-diagram-canvas svg")).toContainText("Start");
  expect(asked).toEqual([]);
});

test("a wide diagram keeps a size you can read and scrolls with the keyboard", async ({ cadenza, page }) => {
  await page.setViewportSize(PHONE);
  const steps = Array.from({ length: 40 }, (_, i) => `S${i}[Step ${i}]`).join("-->");
  await page.goto(`/a/${await diagram(cadenza.seed, "wide-diagram", `graph LR; ${steps}`)}`);
  const canvas = page.locator(".cz-diagram-canvas");
  await expect(canvas.locator("svg")).toBeVisible();
  expect(await overflow(canvas)).toBeGreaterThan(0);
  expect(await pageOverflow(page)).toBe(0);
  expect((await canvas.locator(".node").first().boundingBox())!.height).toBeGreaterThan(20);
  await expect(canvas).toHaveAttribute("tabindex", "0");
});

test("a very long axis title leaves room for the chart", async ({ cadenza, page }) => {
  await page.setViewportSize(PHONE);
  const spec = {
    data: { values: [1, 2, 3].map((n) => ({ day: `Day ${n}`, n })) },
    mark: "bar",
    encoding: { x: { field: "day", type: "nominal", title: LONG_WORD }, y: { field: "n", type: "quantitative", title: LONG_WORD } },
  };
  const id = await cadenza.seed.post("long-axis", {
    session: "s1",
    title: "Long axis",
    template: "data-report",
    data: { chart: spec },
  });
  await page.goto(`/a/${id}`);
  const bars = page.locator(".cz-chart-canvas .mark-rect.role-mark path");
  await expect(bars).toHaveCount(3);
  expect((await bars.last().boundingBox())!.width).toBeGreaterThan(20);
  expect((await bars.last().boundingBox())!.height).toBeGreaterThan(60);
});
