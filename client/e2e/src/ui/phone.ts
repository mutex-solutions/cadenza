// The phone's viewer page in a frame that does what the app does with its WebView: as tall as the page says it is, or
// as big as the window in full screen. No server: the page, the built viewer.js and the agent's page are given to it.
// Playwright loads the app's files as CommonJS, so bridge.ts and hostHtml.ts must not import a workspace package at run time.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page } from "@playwright/test";
import { fromHost, jsCall, type HostPost } from "../../../apps/mobile/src/lib/bridge.ts";
import { EMPTY_PAGE } from "../../../apps/mobile/src/lib/hostFrames.ts";
import { buildHostHtml } from "../../../apps/mobile/src/lib/hostHtml.ts";
import { e2eDir } from "../paths.ts";
import { greyPng } from "../png.ts";

export const ORIGIN = "https://cadenza.test";
export const KEY = "test-key";
export const NONCE = "test-nonce";
const viewerDist = join(e2eDir, "../packages/viewer/dist");
const viewerPart = (name: string) => readFileSync(join(viewerDist, name), "utf8");
const viewerJs = viewerPart("viewer.js");

export const FOLD_OPEN = { width: 933, height: 704 };
export const FOLD_CLOSED = { width: 411, height: 960 };
export const SIZES = {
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
// Rows: in WebKit a list that is one empty block goes to that block's start when its frame gets another height.
const ROWS = Array.from({ length: 100 }, (_, i) => `<p style="margin:0;height:30px">Row ${i}</p>`).join("");
// A screen of its own: as tall as its window, with a list that scrolls inside.
const AGENT_PAGE = `<!doctype html><title>Mock</title><body style="margin:0"><main id="list" style="height:100vh;overflow:auto"><h1>Report</h1>${ROWS}</main>${FORGE}`;
const LONG_PAGE = `<!doctype html><title>Long</title><body style="margin:0"><h1>Long report</h1><div style="height:3000px"></div>${FORGE}`;

export const file = (n: number, name: string, type: string) => ({ sha256: String(n).repeat(64), name, type, size: 100 });
export const FILES: Record<string, string> = {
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
export const picture = (letter: string) => ({ file: { sha256: letter.repeat(64), name: `${letter}.png`, type: "image/png", size: 100 } });

export const WEB_PAGE = { file: file(1, "report.html", "text/html") };

export class Phone {
  full = false;
  height = 0;
  theme: "light" | "dark" = "dark";
  /** The reader's Text size and the phone's together, as on an iPhone. */
  textScale = 1;
  /** Whether a comment button stands at each part. */
  comments = false;
  /** Whether the app has the viewer's parts; else the page asks the server for them. */
  keepsParts = true;
  /** The viewer's files the server refuses, and how many more times. */
  readonly refuses: Record<string, number> = {};
  /** How often the page said that the viewer, or a part of it, was refused. */
  refusals = 0;
  /** The opened pictures the page asked the app to save. */
  readonly saves: string[] = [];
  /** What the page told the app about questions, and the links it asked for. */
  readonly heard: { type: string; ids?: string[]; id?: string; act?: string; url?: string; choice?: number; px?: number }[] = [];
  /** Where the page last said its questions are. */
  places: { id: string; top: number; bottom: number }[] = [];
  private readonly parts: Record<string, { runs: Promise<void>; started: () => void }> = {};
  /** Draws the posts, once the page is open. */
  private draw?: () => Promise<void>;
  readonly page: Page;
  readonly window: { width: number; height: number };

  constructor(page: Page, window: { width: number; height: number }) {
    this.page = page;
    this.window = { ...window };
  }

  /** The document of an agent's web page. */
  agent(n = 0) {
    return this.page.frames().filter((f) => f.url().startsWith(EMPTY_PAGE))[n]!;
  }

  /** A part of the viewer: runs resolves once the page has started it. Until then a big one lets the page answer nothing. */
  part(name: string) {
    let started = () => {};
    const runs = new Promise<void>((done) => (started = done));
    return (this.parts[name] ??= { runs, started });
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
      if (m?.type === "error") this.refusals++;
      if (m?.type === "ready") {
        ready();
        // A page that got its viewer later says so again, and the app draws the posts then.
        await this.draw?.();
      }
      if (m?.type === "resolve" && PICTURES[m.sha256])
        await this.call("resolved", m.id, `data:image/png;base64,${PICTURES[m.sha256]!.toString("base64")}`);
      else if (m?.type === "resolve")
        await this.call("resolved", m.id, `data:text/plain;base64,${Buffer.from(FILES[m.sha256]!).toString("base64")}`);
      // The app keeps the viewer's parts and hands them over when the page asks.
      if (m?.type === "part") {
        await this.call("part", m.name, this.keepsParts ? viewerPart(`viewer-${m.name}.js`) : null);
        this.part(m.name).started();
      }
      if (m?.type === "question" || m?.type === "unplaced" || m?.type === "where" || m?.type === "open") this.heard.push(m);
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
      const name = pathname.replace("/viewer/", "");
      if (this.refuses[name]) {
        this.refuses[name]--;
        return route.fulfill({ status: 503, body: "Service Unavailable" });
      }
      if (pathname.startsWith("/viewer/viewer-"))
        return route.fulfill({ contentType: "text/javascript", body: viewerPart(pathname.slice(8)) });
      if (pathname === "/viewer/viewer.js") return route.fulfill({ contentType: "text/javascript", body: viewerJs });
      return route.fulfill({
        contentType: "text/html",
        body: buildHostHtml({
          serverUrl: ORIGIN,
          theme: this.theme,
          key: KEY,
          nonce: NONCE,
          type: { scale: this.textScale, sans: "", mono: "" },
        }),
      });
    });
    await page.goto(`${ORIGIN}/app`);
    await loaded;
    await this.call("screen", this.window.height);
    if (this.comments) await this.call("comments", { postId: "p1", write: true, counts: {} });
    this.draw = () => this.call("render", [{ id: "p1", title: "Report", attachments, summary_html, staticBlocks }] as HostPost[]);
    await this.draw();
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
    expect((await this.box("#posts iframe")).height).toBeGreaterThan(this.window.height - 80);
  }
}
