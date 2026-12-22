// The phone's viewer page in a frame that does what the app does with its WebView: as tall as the page says it is, or
// as big as the window in full screen. No server: the page, the built viewer.js and the agent's page are given to it.
// Playwright loads the app's files as CommonJS, so bridge.ts and hostHtml.ts must not import a workspace package at run time.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { fromHost, jsCall, type HostPost } from "../../../apps/mobile/src/lib/bridge.ts";
import { buildHostHtml } from "../../../apps/mobile/src/lib/hostHtml.ts";
import { e2eDir } from "../paths.ts";

const ORIGIN = "https://cadenza.test";
const KEY = "test-key";
const viewerJs = readFileSync(join(e2eDir, "../packages/viewer/dist/viewer.js"), "utf8");

/** Window sizes in dp. */
const FOLD_OPEN = { width: 933, height: 704 };
const FOLD_CLOSED = { width: 411, height: 960 };
const SIZES = {
  "Fold unfolded": FOLD_OPEN,
  "Fold folded": FOLD_CLOSED,
  phone: { width: 412, height: 915 },
  "small phone": { width: 360, height: 640 },
};

// Taller than any screen, and it tries to reach the app the ways a hostile page would.
const AGENT_PAGE = `<!doctype html><title>Report</title><body style="margin:0;height:3000px"><h1>Report</h1><script>
  const forged = JSON.stringify({ type: "fullscreen", on: true });
  try { window.ReactNativeWebView.postMessage(forged); } catch {}
  parent.postMessage(forged, "*");
</script>`;

const file = (n: number, name: string, type: string) => ({ sha256: String(n).repeat(64), name, type, size: 100 });
const FILES: Record<string, string> = {
  ["1".repeat(64)]: AGENT_PAGE,
  ["2".repeat(64)]: Array.from({ length: 400 }, (_, i) => `line ${i}`).join("\n"),
};

const WEB_PAGE = { file: file(1, "report.html", "text/html") };

/** The app's side of the WebView. */
class Phone {
  full = false;
  height = 0;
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

  async open(attachments: object[]) {
    const { page } = this;
    let ready = () => {};
    const loaded = new Promise<void>((done) => (ready = done));
    await page.setViewportSize(this.window);
    await page.exposeFunction("toApp", async (raw: string) => {
      const m = fromHost(raw, KEY);
      if (m?.type === "ready") ready();
      if (m?.type === "resolve")
        await this.call("resolved", m.id, `data:text/plain;base64,${Buffer.from(FILES[m.sha256]!).toString("base64")}`);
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
      return route.fulfill({ contentType: "text/html", body: buildHostHtml({ serverUrl: ORIGIN, theme: "dark", key: KEY }) });
    });
    await page.goto(`${ORIGIN}/app`);
    await loaded;
    await this.call("screen", this.window.height);
    await this.call("render", [{ id: "p1", title: "Report", attachments }] as HostPost[]);
  }

  async box(selector: string) {
    return (await this.web.locator(selector).boundingBox())!;
  }

  /** The page box keeps its size once it has settled. */
  async expectPageBox() {
    const { width, height } = this.window;
    await expect
      .poll(async () => Math.round((await this.box(".cz-frame-wrap")).height))
      .toBe(Math.round(Math.min(height * 0.7, height - 180)));
    const box = await this.box(".cz-webpage");
    expect(box.x).toBeCloseTo(16, 0);
    expect(box.width).toBeCloseTo(width - 32, 0);
    // The view is as tall as the whole box, so nothing is cut off.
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
  test(`${name}: a web page gets a tall, full-width box, and Full screen covers the window`, async ({ page }) => {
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
    await expect.poll(() => agent().evaluate(() => window.scrollY)).toBe(500);

    await phone.web.getByRole("button", { name: "Exit full screen" }).click();
    await phone.expectPageBox();
    expect(phone.full).toBe(false);
    expect(await agent().evaluate(() => [document.title, window.scrollY])).toEqual(["kept", 500]);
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
  // Room is left to scroll the screen by.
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
