// The phone's viewer page in a frame that does what the app does with its WebView: as tall as the page says it is, or
// as big as the window in full screen. No server: the page, the built viewer.js and the agent's page are given to it.
// Playwright loads the app's files as CommonJS, so bridge.ts and hostHtml.ts must not import a workspace package at run time.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { fromHost, jsCall, type HostPost } from "../../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml, hostLook } from "../../../apps/mobile/src/lib/hostHtml.ts";
import type { HostQuestion } from "../../../apps/mobile/src/lib/hostQuestions.ts";
import { e2eDir } from "../paths.ts";
import { greyPng } from "../png.ts";

const ORIGIN = "https://cadenza.test";
const KEY = "test-key";
const viewerDist = join(e2eDir, "../packages/viewer/dist");
const viewerJs = readFileSync(join(viewerDist, "viewer.js"), "utf8");

const FOLD_OPEN = { width: 933, height: 704 };
const FOLD_CLOSED = { width: 411, height: 960 };
const SIZES = {
  "Fold unfolded": FOLD_OPEN,
  "Fold folded": FOLD_CLOSED,
  phone: { width: 412, height: 915 },
  "small phone": { width: 360, height: 640 },
};

// Also tries to reach the app the ways a hostile page would.
const FORGE = `<script>
  const forged = JSON.stringify({ type: "fullscreen", on: true });
  try { window.ReactNativeWebView.postMessage(forged); } catch {}
  parent.postMessage(forged, "*");
</script>`;
// A screen of its own: as tall as its window, with a list that scrolls inside.
const AGENT_PAGE = `<!doctype html><title>Mock</title><body style="margin:0"><main id="list" style="height:100vh;overflow:auto"><h1>Report</h1><div style="height:3000px"></div></main>${FORGE}`;
const LONG_PAGE = `<!doctype html><title>Long</title><body style="margin:0"><h1>Long report</h1><div style="height:3000px"></div>${FORGE}`;

const file = (n: number, name: string, type: string) => ({ sha256: String(n).repeat(64), name, type, size: 100 });
const FILES: Record<string, string> = {
  ["1".repeat(64)]: AGENT_PAGE,
  ["7".repeat(64)]: LONG_PAGE,
  ["d".repeat(64)]:
    '<svg xmlns="http://www.w3.org/2000/svg" width="400" height="200"><rect width="400" height="200" fill="white"/><circle cx="200" cy="100" r="60" fill="navy"/></svg>',
  ["e".repeat(64)]:
    '<svg xmlns="http://www.w3.org/2000/svg" width="401" height="200"><rect width="401" height="200" fill="black"/><circle cx="200" cy="100" r="60" fill="skyblue"/></svg>',
  ["2".repeat(64)]: Array.from({ length: 400 }, (_, i) => `line ${i}`).join("\n"),
};

/** Pictures the app has for the page. */
const PICTURES: Record<string, Buffer> = {
  ["a".repeat(64)]: greyPng(800, 600),
  ["b".repeat(64)]: greyPng(600, 1200),
  ["c".repeat(64)]: greyPng(1600, 400),
};
const picture = (letter: string) => ({ file: { sha256: letter.repeat(64), name: `${letter}.png`, type: "image/png", size: 100 } });

const WEB_PAGE = { file: file(1, "report.html", "text/html") };

class Phone {
  full = false;
  height = 0;
  theme: "light" | "dark" = "dark";
  /** The opened pictures the page asked the app to save. */
  readonly saves: string[] = [];
  /** What the page told the app about questions. */
  readonly heard: { type: string; ids?: string[]; id?: string; act?: string; choice?: number; px?: number }[] = [];
  /** Where the page last said its questions are. */
  places: { id: string; top: number; bottom: number }[] = [];
  readonly page: Page;
  readonly window: { width: number; height: number };

  constructor(page: Page, window: { width: number; height: number }) {
    this.page = page;
    this.window = { ...window };
  }

  get web() {
    return this.page.frameLocator("#web");
  }

  async call(...args: Parameters<typeof jsCall>) {
    const frame = this.page.frames().find((f) => f.url() === `${ORIGIN}/`);
    await frame!.evaluate(jsCall(...args));
  }

  /** Lays the WebView out as PostWebView does. */
  async fit() {
    const h = this.full ? this.window.height : Math.max(this.height, 1);
    await this.page.locator("#web").evaluate((el, px) => (el.style.height = `${px}px`), h);
  }

  async resize(window: { width: number; height: number }) {
    Object.assign(this.window, window);
    await this.page.setViewportSize(window);
    await this.call("screen", window.height);
    await this.fit();
  }

  async open(attachments: object[], summary_html = "", staticBlocks = false) {
    const { page } = this;
    let ready = () => {};
    const loaded = new Promise<void>((done) => (ready = done));
    await page.setViewportSize(this.window);
    await page.exposeFunction("toApp", async (raw: string) => {
      const m = fromHost(raw, KEY);
      if (m?.type === "ready") ready();
      if (m?.type === "resolve" && PICTURES[m.sha256])
        await this.call("resolved", m.id, `data:image/png;base64,${PICTURES[m.sha256]!.toString("base64")}`);
      else if (m?.type === "resolve")
        await this.call("resolved", m.id, `data:text/plain;base64,${Buffer.from(FILES[m.sha256]!).toString("base64")}`);
      // The app keeps the viewer's parts and hands them over when the page asks.
      if (m?.type === "part") await this.call("part", m.name, readFileSync(join(viewerDist, `viewer-${m.name}.js`), "utf8"));
      if (m?.type === "question" || m?.type === "unplaced" || m?.type === "where") this.heard.push(m);
      if (m?.type === "saveFile") {
        this.saves.push(m.sha256);
        await this.call("resolved", m.id, "saved");
      }
      if (m?.type === "places") this.places = m.list;
      if (m?.type === "height") this.height = m.px;
      if (m?.type === "fullscreen") this.full = m.on;
      if (m?.type === "height" || m?.type === "fullscreen") await this.fit();
    });
    // Android gives the bridge to every frame, the agent's too.
    await page.addInitScript(() => {
      const { toApp } = window as unknown as { toApp: (raw: string) => void };
      Object.assign(window, { ReactNativeWebView: { postMessage: toApp } });
    });
    await page.route(`${ORIGIN}/**`, (route) => {
      const { pathname } = new URL(route.request().url());
      if (pathname === "/app")
        return route.fulfill({
          contentType: "text/html",
          body: '<body style="margin:0"><iframe id="web" src="/" style="display:block;width:100%;height:160px;border:0"></iframe>',
        });
      if (pathname === "/viewer/viewer.js") return route.fulfill({ contentType: "text/javascript", body: viewerJs });
      return route.fulfill({ contentType: "text/html", body: buildHostHtml({ serverUrl: ORIGIN, theme: this.theme, key: KEY }) });
    });
    await page.goto(`${ORIGIN}/app`);
    await loaded;
    await this.call("screen", this.window.height);
    await this.call("render", [{ id: "p1", title: "Report", attachments, summary_html, staticBlocks }] as HostPost[]);
  }

  async box(selector: string) {
    return (await this.web.locator(selector).boundingBox())!;
  }

  async expectPageBox() {
    const { width, height } = this.window;
    // The app's scroll view brings the page on screen; it is fetched only then.
    await this.web.locator(".cz-page").scrollIntoViewIfNeeded();
    await expect
      .poll(async () => Math.round((await this.box(".cz-page iframe")).height))
      .toBe(Math.round(Math.min(height * 0.7, height - 180)));
    const box = await this.box(".cz-webpage");
    expect(box.x).toBeCloseTo(16, 0);
    expect(box.width).toBeCloseTo(width - 32, 0);
    await expect.poll(async () => (await this.page.locator("#web").boundingBox())!.height).toBeGreaterThan(box.height);
  }

  async expectFullScreen() {
    const all = { x: 0, y: 0, ...this.window };
    await expect.poll(() => this.box(".cz-webpage")).toEqual(all);
    await expect(this.web.getByRole("button", { name: "Exit full screen" })).toBeInViewport({ ratio: 1 });
    expect((await this.box("iframe")).height).toBeGreaterThan(this.window.height - 80);
  }
}

for (const [name, size] of Object.entries(SIZES)) {
  test(`${name}: a web page that is a screen of its own gets a tall, full-width place, and Full screen covers the window`, async ({
    page,
  }) => {
    const phone = new Phone(page, size);
    await phone.open([WEB_PAGE]);
    await phone.expectPageBox();

    // Mark the agent's document: a reload would lose the mark.
    const agent = () => page.frames().find((f) => f.url() === "about:srcdoc")!;
    await agent().evaluate(() => (document.title = "kept"));
    await phone.web.getByRole("button", { name: "Full screen", exact: true }).click();
    await phone.expectFullScreen();
    await page.mouse.move(size.width / 2, size.height / 2);
    await page.mouse.wheel(0, 500);
    await expect.poll(() => agent().evaluate(() => document.getElementById("list")!.scrollTop)).toBe(500);

    await phone.web.getByRole("button", { name: "Exit full screen" }).click();
    await phone.expectPageBox();
    expect(phone.full).toBe(false);
    expect(await agent().evaluate(() => [document.title, document.getElementById("list")!.scrollTop])).toEqual(["kept", 500]);
  });
}

test("folding and rotating resize the box, in full screen too, and Back leaves it", async ({ page }) => {
  const phone = new Phone(page, FOLD_OPEN);
  await phone.open([WEB_PAGE]);
  await phone.expectPageBox();
  await phone.resize(FOLD_CLOSED);
  await phone.expectPageBox();
  await phone.web.getByRole("button", { name: "Full screen", exact: true }).click();
  await phone.expectFullScreen();
  await phone.resize({ width: FOLD_CLOSED.height, height: FOLD_CLOSED.width });
  await phone.expectFullScreen();
  await phone.web.getByRole("button", { name: "Exit full screen" }).click();
  await phone.expectPageBox();
  expect(phone.height).toBeLessThanOrEqual(FOLD_CLOSED.width - 90);
  await phone.web.getByRole("button", { name: "Full screen", exact: true }).click();
  await phone.expectFullScreen();
  await phone.resize(FOLD_OPEN);
  await phone.expectFullScreen();
  await phone.call("leaveFullScreen");
  await phone.expectPageBox();
  expect(phone.full).toBe(false);
});

test("a swiped-to web page is still the one shown after full screen and a fold", async ({ page }) => {
  const phone = new Phone(page, FOLD_CLOSED);
  await phone.open([{ file: file(2, "notes.txt", "text/plain") }, WEB_PAGE]);
  await phone.web.getByRole("button", { name: /next/i }).click();
  const button = phone.web.getByRole("button", { name: "Full screen", exact: true });
  await expect(button).toBeInViewport({ ratio: 1 });
  await button.click();
  await phone.expectFullScreen();
  await phone.resize({ width: 360, height: 640 });
  await phone.web.getByRole("button", { name: "Exit full screen" }).click();
  await expect(button).toBeInViewport({ ratio: 1 });
});

test("a long web page is drawn whole in the post: no box, no button, and the app's view grows with it", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  await phone.open([{ file: file(7, "long.html", "text/html") }]);
  await expect.poll(async () => (await phone.box(".cz-page iframe")).height).toBeGreaterThan(3000);
  expect((await phone.box(".cz-page iframe")).height).toBeLessThan(3200);
  await expect.poll(() => phone.height).toBeGreaterThan(3000);
  await expect(phone.web.locator(".cz-page")).not.toHaveClass(/cz-measuring/);
  await expect(phone.web.locator(".cz-page-line")).toBeHidden();
  // The page is shown as it was made: the browser's black, also on the phone's dark screen.
  const agent = page.frames().find((f) => f.url() === "about:srcdoc")!;
  expect(await agent.evaluate(() => getComputedStyle(document.querySelector("h1")!).color)).toBe("rgb(0, 0, 0)");
  expect(phone.full).toBe(false);
});

test("a white page of an agent's stays white on the phone's dark screen, with nothing to choose under it", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  phone.theme = "dark";
  FILES["8".repeat(64)] = `<!doctype html><body style="background:#fff;color:#222"><h1>Own</h1><p>Words</p>`;
  FILES["9".repeat(64)] = `<!doctype html><body style="background:var(--cz-bg,#fff);color:var(--cz-text,#222)"><h1>Mine</h1>`;
  await phone.open([{ file: file(8, "own.html", "text/html") }]);
  const agent = () => page.frames().find((f) => f.url() === "about:srcdoc")!;
  const paper = () => agent().evaluate(() => [getComputedStyle(document.body).backgroundColor, getComputedStyle(document.body).color]);
  await expect(phone.web.locator(".cz-page")).not.toHaveClass(/cz-measuring/);
  expect(await paper()).toEqual(["rgb(255, 255, 255)", "rgb(34, 34, 34)"]);
  await expect(phone.web.locator(".cz-page-line")).toBeHidden();
  expect(await phone.web.locator(".cz-page-line button").count()).toBe(1);
  // One that uses the variables has the phone's colors.
  await phone.call("render", [{ id: "p2", title: "Mine", attachments: [{ file: file(9, "mine.html", "text/html") }] }] as HostPost[]);
  await expect(phone.web.locator(".cz-page")).not.toHaveClass(/cz-measuring/);
  const ink = await phone.web.locator("body").evaluate((el) => getComputedStyle(el).color);
  await expect.poll(async () => (await paper())[1]).toBe(ink);
});

for (const theme of ["light", "dark"] as const)
  test(`a filled block without colors takes the phone's ${theme} look and its own name, one with its own keeps them`, async ({ page }) => {
    const phone = new Phone(page, SIZES.phone);
    phone.theme = theme;
    // Names of its own: the files stay for the tests after it.
    const sha = (n: number) => `c${n}`.repeat(32);
    FILES[sha(3)] = "<h2>Week 12</h2><table><tr><td>Sales</td></tr></table>";
    FILES[sha(4)] = "<style>body{background:#fff0c8;color:#783c00}</style><h2>Mine</h2><p>x</p><table><tr><td>y</td></tr></table>";
    const slot = (n: number, name: string) => ({
      name: `added_${n - 2}`,
      label: "",
      block: "webpage",
      value: { file: { ...file(n, `${name}.html`, "text/html"), sha256: sha(n), block: { name, version: 1 } } },
    });
    await phone.open([{ data: { template: "t", version: 1, slots: [slot(3, "weekly-numbers"), slot(4, "own-paper")] } }]);
    await expect(phone.web.locator(".cz-page.cz-measuring")).toHaveCount(0);
    await expect(phone.web.locator(".cz-slot > h3")).toHaveText(["Weekly numbers", "Own paper"]);
    const app = await phone.web.locator(".cz-root").evaluate((el) => {
      const { color, fontFamily } = getComputedStyle(el);
      return { ground: getComputedStyle(document.body).backgroundColor, color, fontFamily };
    });
    const look = (n: number) =>
      phone.web
        .frameLocator("iframe")
        .nth(n)
        .locator("td")
        .evaluate((el) => {
          const { color, fontFamily } = getComputedStyle(el);
          const ground = [document.body, document.documentElement].map((at) => getComputedStyle(at).backgroundColor);
          return { ground: ground.find((c) => c !== "rgba(0, 0, 0, 0)"), color, fontFamily };
        });
    expect(await look(0)).toEqual(app);
    expect(await look(1)).toEqual({ ...app, ground: "rgb(255, 240, 200)", color: "rgb(120, 60, 0)" });
  });

test("an agent's page can't turn full screen on", async ({ page }) => {
  const phone = new Phone(page, FOLD_OPEN);
  await phone.open([WEB_PAGE]);
  await expect(phone.web.frameLocator("iframe").getByRole("heading", { name: "Report" })).toBeVisible();
  // A click the page's own script makes is not the reader's.
  await phone.web.locator(".cz-fullscreen-btn").evaluate((el: HTMLElement) => el.click());
  await phone.web.locator(".cz-fullscreen-btn").evaluate((el: HTMLElement) => el.click());
  await phone.expectPageBox();
  expect(phone.full).toBe(false);
});

test("text keeps its reading width beside a wide web page, and code gets its height from the screen", async ({ page }) => {
  const phone = new Phone(page, FOLD_OPEN);
  await phone.open([
    {
      data: {
        template: "test",
        slots: [
          { name: "notes", label: "Notes", block: "text", value: { md: "Words", html: `<p>${"Words ".repeat(200)}</p>` } },
          { name: "code", label: "Code", block: "code", value: { code: FILES["2".repeat(64)] } },
          { name: "video", label: "Video", block: "video", value: { file: file(3, "demo.mp4", "video/mp4") } },
          { name: "page", label: "Page", block: "webpage", value: WEB_PAGE },
        ],
      },
    },
  ]);
  await phone.expectPageBox();
  expect((await phone.box(".cz-md")).width).toBeCloseTo(780, 0);
  await expect.poll(async () => Math.round((await phone.box(".cz-code-body")).height)).toBe(Math.round(FOLD_OPEN.height * 0.7));
  expect(await phone.web.locator("video").evaluate((el) => parseFloat(getComputedStyle(el).maxHeight))).toBeCloseTo(
    FOLD_OPEN.height * 0.7,
    0,
  );
});

const slot = (name: string) => ({ name, label: name, block: "text", value: { md: name, html: `<p>${"Words ".repeat(120)}</p>` } });
const PLAN = { index: 0, data: { template: "test", slots: [slot("goal"), slot("risks"), slot("cost")] } };
const question = (id: string, attachment: number, block: string): HostQuestion => ({
  id,
  at: { attachment, block },
  head: "2 of 3 · Claude Code asks",
  before: "Who can answer.\n\nWho can read it.\n\nNo queue.",
  html: "<p>Which way should the migration run, and who watches it?</p>",
  open: true,
  choices: [
    { text: "One night, all at once, with the whole team awake", on: true, tag: "Recommended" },
    { text: "Account by account over a week", on: false },
  ],
  reason: "It is the shortest time with two systems.",
  attach: { count: 2, label: "Attach files, 2 attached", picture: "Photos and videos", artifact: "Attach an artifact" },
  words: { text: "Add your own words", empty: true, label: "Add your own words" },
  buttons: [
    { act: "skip", label: "Skip" },
    { act: "queue", label: "Add to queue" },
    { act: "send", label: "Send", main: true },
  ],
});

for (const [name, size] of Object.entries(SIZES)) {
  test(`${name}: a question sits after its part, fits, and its taps reach the app`, async ({ page }) => {
    const phone = new Phone(page, size);
    await phone.open([PLAN]);
    await phone.call("questions", "p1", [question("q1", 0, "risks"), question("q2", 0, "gone")]);
    await expect.poll(() => phone.heard.find((m) => m.type === "unplaced")?.ids).toEqual(["q2"]);
    const [risks, card, cost] = [
      await phone.box('[data-slot="risks"].cz-slot'),
      await phone.box(".cz-q"),
      await phone.box('[data-slot="cost"]'),
    ];
    expect(card.y).toBeGreaterThanOrEqual(risks.y + risks.height);
    expect(card.y + card.height).toBeLessThanOrEqual(cost.y);
    expect(card.x + card.width).toBeLessThanOrEqual(size.width);
    await phone.fit();
    const notice = phone.web.locator(".cz-q-note").filter({ hasText: "Who can answer." });
    const lines = await notice.evaluate((el) => el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight));
    expect(lines).toBeGreaterThanOrEqual(4.9);
    if (process.env.SHOTS) await phone.web.locator(".cz-q").screenshot({ path: `${process.env.SHOTS}/${name}.png` });
    for (const b of await phone.web.locator(".cz-q button").all()) {
      const box = (await b.boundingBox())!;
      expect(box.height).toBeGreaterThanOrEqual(44);
      expect(box.x + box.width).toBeLessThanOrEqual(card.x + card.width);
    }
    const clip = phone.web.getByRole("button", { name: "Attach files, 2 attached" });
    await expect(clip).toHaveText("2");
    await clip.click();
    await phone.web.getByRole("button", { name: "Photos and videos" }).click();
    await phone.web.getByRole("button", { name: "Attach an artifact" }).click();
    await phone.web.getByRole("radio", { name: /Account by account/ }).click();
    await phone.web.getByRole("button", { name: "Add your own words" }).click();
    await phone.web.getByRole("button", { name: "Send" }).click();
    // A click a script makes is not the reader's.
    await phone.web.getByRole("button", { name: "Skip" }).evaluate((el: HTMLElement) => el.click());
    await phone.call("where", "q1");
    await expect.poll(() => phone.heard.find((m) => m.type === "where")?.px).toBeCloseTo(card.y, 0);
    expect(phone.heard.filter((m) => m.type === "question").map((m) => [m.act, m.choice])).toEqual([
      ["files", undefined],
      ["picture", undefined],
      ["artifact", undefined],
      ["choose", 1],
      ["write", undefined],
      ["send", undefined],
    ]);
  });
}

test("looking for a question in another attachment swipes to it", async ({ page }) => {
  const phone = new Phone(page, FOLD_CLOSED);
  await phone.open([PLAN, { ...PLAN, index: 1 }]);
  await phone.call("questions", "p1", [question("q1", 1, "goal")]);
  await expect(phone.web.locator(".cz-q")).not.toBeInViewport();
  await phone.call("where", "q1");
  await expect(phone.web.locator(".cz-q")).toBeInViewport();
});

test("looking for a question on another page opens that page first", async ({ page }) => {
  const phone = new Phone(page, FOLD_CLOSED);
  const pages = [
    { id: "aims", title: "Aims", slots: ["goal"] },
    { id: "money", title: "Money", slots: ["risks", "cost"] },
  ];
  await phone.open([{ ...PLAN, data: { ...PLAN.data, pages } }]);
  await phone.call("questions", "p1", [question("q1", 0, "risks")]);
  await expect(phone.web.locator(".cz-q")).toBeHidden();
  await phone.call("where", "q1");
  await expect(phone.web.locator(".cz-q")).toBeVisible();
  await expect.poll(() => phone.heard.find((m) => m.type === "where")?.px).toBeGreaterThan(100);
});

test("a screen reader hears a section's heading without its letter, which still shows", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  await phone.open([PLAN]);
  const heading = phone.web.locator(".cz-slot > h3").first();
  await expect(heading).toBeVisible();
  expect(await heading.evaluate((el) => getComputedStyle(el, "::before").content)).toContain("counter(blk, upper-alpha)");
  // Chromium's own accessibility tree, which Android's WebView hands to TalkBack.
  const cdp = await page.context().newCDPSession(page);
  const { frameTree } = await cdp.send("Page.getFrameTree");
  const { nodes } = await cdp.send("Accessibility.getFullAXTree", { frameId: frameTree.childFrames![0]!.frame.id });
  const parts = nodes.filter((n) => n.role?.value === "heading").map((n) => n.name?.value as string);
  expect(parts).toEqual(["goal", "risks", "cost"]);
});

const PAGES = [
  { id: "aims", title: "Aims", slots: ["goal"] },
  { id: "money", title: "Money", slots: ["risks", "details", "flow", "sales", "cost"] },
];
const SALES = {
  data: { values: [1, 2, 3].map((n) => ({ month: `M${n}`, sold: n * 10 })) },
  mark: "bar",
  encoding: { x: { field: "month", type: "ordinal" }, y: { field: "sold", type: "quantitative" } },
};
const DRAWN = {
  index: 0,
  data: {
    template: "test",
    slots: [
      slot("goal"),
      slot("risks"),
      { ...slot("details"), heading: "Details", folded: true },
      { name: "flow", label: "Flow", block: "diagram", value: { mermaid: "flowchart LR\n  A[Plan] --> B[Ship]" } },
      { name: "sales", label: "Sales", block: "chart", value: SALES },
      slot("cost"),
    ],
    pages: PAGES,
  },
};

test("light and dark switch in place: the page, the open part and Contents stay, and drawings follow", async ({ page }) => {
  const phone = new Phone(page, FOLD_CLOSED);
  await phone.open([DRAWN]);
  await phone.call("openPage", "p1", { page: "money" }, "push");
  await phone.web.getByRole("button", { name: "Details" }).click();
  const [flow, bar] = [phone.web.locator(".cz-diagram-canvas svg"), phone.web.locator(".cz-chart-canvas svg .mark-rect path").first()];
  await expect(flow).toBeVisible();
  await expect(bar).toBeVisible();
  const words = flow.locator(".nodeLabel, text").first();
  const inkOf = (el: Element) => getComputedStyle(el).color + getComputedStyle(el).fill;
  const before = { flow: await words.evaluate(inkOf), bar: await bar.getAttribute("fill"), height: phone.height };
  await page.evaluate(() => window.scrollTo(0, 700));
  // A reload would lose the mark.
  await phone.web.locator("html").evaluate((el) => (el.dataset.mark = "kept"));

  const { theme, css } = hostLook({ theme: "light" });
  await phone.call("look", theme, css);
  await expect.poll(() => bar.getAttribute("fill")).not.toBe(before.bar);
  await expect.poll(() => words.evaluate(inkOf)).not.toBe(before.flow);
  await expect(phone.web.locator("html")).toHaveCSS("color-scheme", "light");
  await expect(phone.web.locator("html")).toHaveAttribute("data-mark", "kept");
  await expect(phone.web.getByRole("button", { name: "Details" })).toHaveAttribute("aria-expanded", "true");
  await expect(phone.web.locator('.cz-page[data-page="money"]')).toBeVisible();
  expect(await page.evaluate(() => window.scrollY)).toBe(700);
  expect(Math.abs(phone.height - before.height)).toBeLessThanOrEqual(2);

  await phone.call("pressPage", "p1", "contents");
  const contents = phone.web.getByRole("link", { name: /Aims/ });
  await expect(contents).toBeVisible();
  const dark = hostLook({ theme: "dark" });
  await phone.call("look", dark.theme, dark.css);
  await expect(phone.web.locator("html")).toHaveCSS("color-scheme", "dark");
  await expect(contents).toBeVisible();
  // The drawings wait until they show again, with a width to fill.
  await phone.call("pageBack", "p1");
  await expect(bar).toBeAttached();
  // The app scrolls back to where the reader was; a drawing off the screen waits.
  await bar.scrollIntoViewIfNeeded();
  await expect.poll(() => bar.getAttribute("fill")).toBe(before.bar);
  await words.scrollIntoViewIfNeeded();
  await expect.poll(() => words.evaluate(inkOf)).toBe(before.flow);
  expect((await phone.box(".cz-chart-canvas svg")).width).toBeGreaterThan(300);
});

test("a web address in a diagram can still be copied after light and dark switch", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const value = { mermaid: 'flowchart LR\n  A["https://example.org/plan"] --> B[Ship]' };
  const slot = { name: "flow", label: "Flow", block: "diagram", value };
  await phone.open([{ template: "t", version: 1, data: { template: "t", version: 1, slots: [slot] } }]);
  const flow = phone.web.locator(".cz-diagram-canvas svg");
  const words = flow.locator(".nodeLabel, text").first();
  await expect(flow).toBeVisible();
  const textOf = () => words.evaluate((el) => el.textContent);
  expect(await textOf()).toBe("https://example.org/plan");
  await flow.evaluate((el) => (el.dataset.mark = "old"));
  const { theme, css } = hostLook({ theme: "light" });
  await phone.call("look", theme, css);
  await expect(phone.web.locator(".cz-diagram-canvas svg:not([data-mark])")).toBeVisible();
  await expect.poll(textOf).toBe("https://example.org/plan");
});

test("the page says where the questions on the page shown are", async ({ page }) => {
  const phone = new Phone(page, FOLD_CLOSED);
  await phone.open([DRAWN]);
  await phone.call("questions", "p1", [question("q1", 0, "goal"), question("q2", 0, "risks"), question("q3", 0, "cost")]);
  await expect.poll(() => phone.places.map((p) => p.id)).toEqual(["q1"]);
  await phone.call("openPage", "p1", { page: "money" }, "push");
  await expect.poll(() => phone.places.map((p) => p.id)).toEqual(["q2", "q3"]);
  const last = phone.web.locator('[data-q="q3"]');
  await expect.poll(async () => Math.abs(phone.places[1]!.top - (await last.boundingBox())!.y)).toBeLessThanOrEqual(1);
  // An open part pushes what is under it down.
  const was = phone.places[1]!.top;
  await phone.web.getByRole("button", { name: "Details" }).click();
  await expect.poll(() => phone.places[1]!.top).toBeGreaterThan(was + 100);
});

test("pictures keep their place before they come, and small ones in a gallery aren't drawn larger", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  // Names of its own: other tests give the app files under the plain ones, and these must never be answered.
  const sha = (n: number) => `b${n}`.repeat(32);
  const picture = (n: number, width: number, height: number) => ({
    ...file(n, `${n}.webp`, "image/webp"),
    sha256: sha(n),
    width,
    height,
  });
  const shots = [
    { file: picture(5, 60, 40), caption: "Small" },
    { file: picture(6, 1600, 800), caption: "Wide" },
  ];
  const gallery = { name: "g", block: "gallery", label: "Shots", value: shots };
  const one = { ...gallery, name: "o", label: "One", value: [{ file: picture(8, 60, 40), caption: "Alone" }] };
  // The app is never answered: FILES has none of them.
  await phone.open(
    [
      { file: picture(3, 300, 150) },
      { file: picture(4, 1600, 800) },
      { template: "t", version: 1, data: { template: "t", version: 1, slots: [gallery, one] } },
    ],
    `<p><img src="cadenza-file:${sha(3)}" alt="In the text"></p>`,
  );
  const size = async (selector: string) => {
    const { width, height } = await phone.box(selector);
    return [Math.round(width), Math.round(height)];
  };
  expect(await size(".cz-host-summary img")).toEqual([300, 150]);
  // The box a pin is placed in ends where the picture does.
  expect(await size('.cz-pick-area:has(> img[alt="3.webp"])')).toEqual([300, 150]);
  const wide = SIZES.phone.width - 32;
  await expect.poll(async () => Math.abs((await size('.cz-image img[alt="4.webp"]'))[1]! - wide / 2)).toBeLessThan(3);
  expect((await size('.cz-gallery-item img[alt="Small"]'))[0]).toBeLessThan(65);
  const [item] = await size(".cz-gallery-item:nth-child(2)");
  expect(item).toBeLessThan(wide);
  expect((await size('.cz-gallery-item img[alt="Wide"]'))[0]).toBe(item);
  // However quick, a swipe goes one picture on, and at the last one it doesn't go on to what is around the row.
  await expect(phone.web.locator(".cz-gallery-item").first()).toHaveCSS("scroll-snap-stop", "always");
  await expect(phone.web.locator(".cz-gallery").first()).toHaveCSS("overscroll-behavior-x", "contain");
  // One picture has nowhere to go: a swipe on it moves the row of attachments around it.
  await expect(phone.web.locator(".cz-gallery").last()).toHaveCSS("overscroll-behavior-x", "auto");
});

test("a picture in a canvas's text has its own size once it is there, whatever the post says", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const f = { ...file(3, "p.png", "image/png"), width: 300, height: 200 };
  await phone.open([{ file: f }], `<p><img src="cadenza-file:${f.sha256}" alt="In the text"></p>`);
  const img = phone.web.locator(".cz-host-summary img");
  expect((await img.boundingBox())!.width).toBe(300);
  await img.evaluate((node: HTMLImageElement) => {
    const canvas = document.createElement("canvas");
    canvas.width = 60;
    canvas.height = 40;
    node.src = canvas.toDataURL();
  });
  await expect.poll(() => img.evaluate((node: HTMLImageElement) => [node.naturalWidth, node.clientWidth])).toEqual([60, 60]);
});

test("a comparison of wide pictures is as wide as the screen's column, with both names on it", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  const side = (n: number) => ({ file: { ...file(n, `${n}.webp`, "image/webp"), width: 1600, height: 900 } });
  const slot = { name: "c", block: "compare", label: "Compare", value: { before: side(5), after: side(6) } };
  await phone.open([{ template: "t", version: 1, data: { template: "t", version: 1, slots: [slot] } }]);
  const column = SIZES.phone.width - 32;
  await expect(phone.web.locator(".cz-compare img")).toHaveCount(2);
  for (const img of await phone.web.locator(".cz-compare img").all()) expect((await img.boundingBox())!.width).toBeLessThanOrEqual(column);
  const [box, after] = [await phone.box(".cz-compare"), await phone.box(".cz-tag-after")];
  expect(after.x + after.width).toBeLessThanOrEqual(box.x + box.width);
});

/** A finger that goes from one place to another in a few quick steps, as Chrome's own touch input. */
async function swipe(page: Page, from: [number, number], to: [number, number], steps = 3) {
  const cdp = await page.context().newCDPSession(page);
  const at = (n: number) => [{ x: from[0] + ((to[0] - from[0]) * n) / steps, y: from[1] + ((to[1] - from[1]) * n) / steps }];
  await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: at(0) });
  for (let n = 1; n <= steps; n++) await cdp.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: at(n) });
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
}

test.describe("an opened picture", () => {
  test.use({ hasTouch: true });

  for (const [name, size] of Object.entries(SIZES))
    test(`${name}: fills the screen, a quick slanted swipe goes on, a swipe down closes it`, async ({ page }) => {
      const phone = new Phone(page, size);
      await phone.open([picture("a"), picture("b"), picture("c")]);
      await phone.web.getByRole("button", { name: "Open picture: a.png" }).tap();
      const viewer = phone.web.getByRole("dialog", { name: /^Picture/ });
      const says = (text: string) => expect(viewer).toHaveAccessibleName(new RegExp(`^Picture ${text}`));
      await says("1 of 3");
      await expect.poll(() => phone.full).toBe(true);
      await expect.poll(() => phone.box(".cz-over")).toEqual({ x: 0, y: 0, ...size });
      const shown = viewer.locator(".cz-over-plate img");
      await expect(shown).toBeInViewport({ ratio: 0.99 });
      for (const button of ["Close", "Download picture", "Share picture"])
        await expect(viewer.getByRole("button", { name: button })).toBeInViewport({ ratio: 1 });

      const [x, y] = [size.width / 2, size.height / 2];
      await swipe(page, [x + 60, y], [x - 60, y + 50]);
      await says("2 of 3");
      await swipe(page, [x - 60, y], [x + 60, y - 50]);
      await says("1 of 3");
      await viewer.getByRole("button", { name: "Download picture" }).tap();
      await expect.poll(() => phone.saves).toEqual(["a".repeat(64)]);
      await swipe(page, [x, y - 80], [x + 30, y + 120]);
      await expect(viewer).toHaveCount(0);
      await expect.poll(() => phone.full).toBe(false);
    });

  test("goes with the phone's Back, and the post is where it was", async ({ page }) => {
    const phone = new Phone(page, SIZES.phone);
    await phone.open([picture("a"), picture("b")]);
    await phone.web.getByRole("button", { name: "Open picture: b.png" }).tap();
    await expect(phone.web.getByRole("dialog")).toHaveCount(1);
    await phone.call("leaveFullScreen");
    await expect(phone.web.getByRole("dialog")).toHaveCount(0);
    await expect(phone.web.getByRole("button", { name: "Open picture: b.png" })).toBeFocused();
  });
});

// Pictures for the eye, when CADENZA_SHOTS names a folder: sample pages as the phone draws them, light and dark.
if (process.env.CADENZA_SHOTS)
  for (const theme of ["light", "dark"] as const)
    for (const name of ["report", "variables", "dashboard", "dark-design", "plan-badges"])
      test(`pictures: phone ${name} ${theme}`, async ({ page }) => {
        const phone = new Phone(page, { width: 390, height: 844 });
        phone.theme = theme;
        FILES["9".repeat(64)] = readFileSync(join(e2eDir, "src/ui/pages", `${name}.html`), "utf8");
        await phone.open([{ file: file(9, `${name}.html`, "text/html") }], "<p>The summary of the post, above the page.</p>");
        await expect(phone.web.locator(".cz-page")).not.toHaveClass(/cz-measuring/);
        await page.waitForTimeout(400);
        await page.screenshot({
          path: join(process.env.CADENZA_SHOTS!, `phone-${name}-390-${theme}.png`),
          fullPage: true,
          animations: "disabled",
        });
      });

test("a page question stays above its first block and Contents counts open questions", async ({ page }) => {
  const phone = new Phone(page, FOLD_CLOSED);
  await phone.open([DRAWN]);
  const ask = question("q1", 0, "goal");
  ask.at.page = "aims";
  await phone.call("questions", "p1", [ask, question("q2", 0, "goal"), question("q3", 0, "details")], { aims: 2, money: 1 });
  const parts = phone.web.locator('[data-page="aims"] > .cz-place, [data-page="aims"] > .cz-slot');
  await expect(parts.first()).toHaveClass("cz-place");
  await phone.call("pressPage", "p1", "contents");
  await expect(phone.web.locator(".cz-contents-page")).toHaveText(["Aims2", "Money1"]);
  await phone.call("questions", "p1", [ask], { aims: 1 });
  await expect(phone.web.locator(".cz-contents-page")).toHaveText(["Aims1", "Money"]);
  await phone.call("pageBack", "p1");
  await expect(phone.web.locator('[data-q="q1"]')).toHaveCount(1);
});

test("Contents keeps the open count beside a wrapping page title", async ({ page }) => {
  const phone = new Phone(page, { width: 390, height: 844 });
  const pages = [
    { ...PAGES[0], title: "Đường lên Đà Lạt và những điều cần chuẩn bị" },
    { ...PAGES[1], title: "Những địa điểm ngắm bình minh trên đường về thành phố Hồ Chí Minh cùng gia đình" },
  ];
  await phone.open([{ ...DRAWN, data: { ...DRAWN.data, pages } }]);
  const ask = question("q1", 0, "goal");
  ask.at.page = "aims";
  await phone.call("questions", "p1", [ask], { aims: 1 });
  const look = hostLook({ theme: "dark", type: { scale: 2, sans: "", mono: "" } });
  await phone.call("look", look.theme, look.css);
  const send = phone.web.getByRole("button", { name: "Send", exact: true });
  await expect(send).toBeVisible();
  expect.soft(await send.evaluate((el) => el.getBoundingClientRect().right)).toBeLessThanOrEqual(390);
  await phone.call("pressPage", "p1", "contents");
  const badge = await phone.box(".cz-page-left");
  const link = (await phone.web.locator(".cz-contents-page").first().boundingBox())!;
  expect.soft(Math.abs(badge.y + badge.height / 2 - link.y - link.height / 2)).toBeLessThan(2);
});

test("the open drawing follows the phone theme without reloading the page", async ({ page }) => {
  const phone = new Phone(page, { width: 390, height: 844 });
  await phone.open([]);
  const png = picture("a");
  const drawing = { shapes: 1, png: png.file.sha256, svg: "d".repeat(64), svg_dark: "e".repeat(64) };
  const scene = { file: { ...file(3, "plan.excalidraw", "application/octet-stream"), drawing } };
  await phone.call("render", [{ id: "p1", title: "Plan", drawing: true, attachments: [png, scene] }] as HostPost[]);
  const image = phone.web.locator(".cz-pick-area img").first();
  const width = () => image.evaluate((img: HTMLImageElement) => img.naturalWidth);
  await expect.poll(width).toBe(401);
  for (const theme of ["light", "dark"] as const) {
    await phone.call("look", theme, hostLook({ theme }).css);
    await expect.poll(width).toBe(theme === "light" ? 400 : 401);
  }
});

const sample = { ...file(4, "week.html", "text/html"), block: { name: "weekly", version: 1, data: {}, pictures: [picture("a").file] } };
FILES[sample.sha256] =
  `<!doctype html><body style="margin:0;height:220px"><h1 style="margin:0">Weekly report</h1><img width="40" data-cz-file="a.png"><script>document.querySelector("h1").textContent="Interactive";fetch("https://outside.test/").catch(()=>{});</script>`;
function customBlocks(count: number) {
  return [
    {
      index: 0,
      template: "weekly",
      data: {
        template: "weekly",
        slots: Array.from({ length: count }, (_, i) => ({
          name: `part${i}`,
          label: `Part ${i}`,
          block: "webpage",
          value: { file: sample },
        })),
      },
    },
  ];
}

test("custom blocks keep their height and pictures as the phone scrolls, without outside requests", async ({ page }) => {
  const outside: string[] = [];
  await page.route("https://outside.test/**", (route) => {
    outside.push(route.request().url());
    return route.abort();
  });
  const phone = new Phone(page, SIZES.phone);
  await phone.open(customBlocks(6));
  const frames = phone.web.locator("iframe");
  await expect(frames).toHaveCount(6);
  await expect(frames.first().contentFrame().locator("h1")).toHaveText("Interactive");
  await expect(frames.last().contentFrame().locator("img")).toHaveJSProperty("naturalWidth", 800);
  const heights = () => frames.evaluateAll((els) => els.map((el) => el.getBoundingClientRect().height));
  await expect.poll(heights).toEqual(Array(6).fill(220));
  // The inner frames report first. Only after the WebView takes the height of the post can its parent scroll it.
  await expect(phone.web.locator(".cz-page:not(.cz-measuring) iframe")).toHaveCount(6);
  const postHeight = Math.ceil((await phone.box("#posts")).height);
  await expect.poll(async () => (await page.locator("#web").boundingBox())?.height).toBe(postHeight);
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  await expect(frames.last()).toBeInViewport();
  expect(await heights()).toEqual(Array(6).fill(220));
  expect(outside).toEqual([]);
});

test("a custom block opened from a file stays static on the phone", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  await phone.open(customBlocks(1), "", true);
  const frame = phone.web.frameLocator("iframe");
  await expect(frame.locator("h1")).toHaveText("Weekly report");
  await expect(frame.locator("img")).toHaveJSProperty("naturalWidth", 800);
});

test("the phone shows a note's custom block where it was written", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  await phone.open([{ index: 0, file: sample }], `<p>Before <img alt="Card" src="cadenza-file:${sample.sha256}"> after</p>`);
  await expect(phone.web.locator(".cz-host-summary iframe")).toHaveCount(1);
  await expect(phone.web.locator("iframe")).toHaveCount(1);
});
