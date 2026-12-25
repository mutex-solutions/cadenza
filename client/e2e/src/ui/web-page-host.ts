// The page around the viewer for the web page tests: the web app's themes ("web", with the app's own frame document)
// or a copy page's policy ("public", where no script of the agent's page runs), and what the tests measure with.
import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Frame, type Page } from "@playwright/test";
import { e2eDir, repoRoot } from "../paths.ts";

const ORIGIN = "https://cadenza.test";
const dist = join(e2eDir, "../packages/viewer/dist");
const read = (path: string) => readFileSync(path, "utf8");
const pageHtml = (name: string) => read(join(e2eDir, "src/ui/pages", `${name}.html`));
const headers = read(join(repoRoot, "internal/adapters/webapp/headers.go"));
const HASH = /PageLinksHash = "([^"]+)"/.exec(headers)![1]!;
const FRAME_POLICY = `${/WebPagePolicy = "([^"]+)"/.exec(headers)![1]!}; sandbox allow-scripts; frame-ancestors 'self'`;
// As internal/adapters/publicpage builds it for a copy's page.
const COPY_POLICY = `default-src 'none'; script-src 'self' ${HASH}; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self'; frame-src 'self' blob: data:; font-src 'self' data:; base-uri 'none'; form-action 'none'`;
/** Where pictures go when CADENZA_SHOTS names a folder. */
export const SHOTS = process.env.CADENZA_SHOTS;

type Kind = "web" | "public";
export interface Theme {
  scheme: string;
  mode: "light" | "dark";
}

const sha = (name: string) =>
  name
    .replace(/[^a-z0-9]/g, "")
    .padEnd(64, "0")
    .slice(0, 64);

/** The page around the viewer: the web app's theme variables and the names the viewer reads, or a copy page's own. */
function hostHtml(kind: Kind, t: Theme, names: string[]): string {
  const posts = names.map((name, index) => ({ index, file: { sha256: sha(name), name: `${name}.html`, type: "text/html", size: 1 } }));
  const look =
    kind === "web"
      ? `<link rel="stylesheet" href="/tokens.css"><style>
:root{--cz-bg:var(--bg);--cz-surface:var(--sheet);--cz-line:var(--line);--cz-text:var(--ink);--cz-muted:var(--muted);--cz-accent:var(--pencil);--cz-good:var(--good);--cz-bad:var(--bad);--cz-warn:var(--warn);--cz-mono:var(--mono);--cz-radius:.5rem}
body{margin:0;background:var(--bg);color:var(--ink);font:400 .875rem/1.5 var(--ui,var(--mono))}
.cz-body .cz-root{font-family:var(--prose)}.cz-body .cz-md{font-size:1rem;line-height:1.65}</style>`
      : `<style>:root{color-scheme:light dark;--bg:#f4f4f5;--sheet:#fff;--ink:#0c0c0e;--muted:#6a6a72;--line:#dedee2;--surface:#f8f8f9;--link:#5b3df5}
@media (prefers-color-scheme:dark){:root{--bg:#09090b;--sheet:#111114;--ink:#e9e9ee;--muted:#8a8a95;--line:#2f2f33;--surface:#1e1e21;--link:#a594ff}}
body{margin:0;font:1rem/1.6 system-ui,sans-serif;color:var(--ink);background:var(--bg);--cz-bg:var(--sheet);--cz-surface:var(--surface);--cz-line:var(--line);--cz-text:var(--ink);--cz-muted:var(--muted);--cz-accent:var(--link)}</style>`;
  return `<!doctype html><html data-scheme="${t.scheme}" data-mode="${t.mode}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">${look}</head>
<body><main class="cz-body" style="max-width:46rem;margin:0 auto;padding:1rem 1.25rem 4rem">
<p id="above">The artifact's own text above the page.</p><div id="view"></div><p id="below">The artifact's own text below the page.</p></main>
<script type="application/json" id="posts">${JSON.stringify(posts)}</script>
<script src="/viewer/viewer.js"></script><script src="/boot.js"></script></body></html>`;
}

const BOOT = (kind: Kind) => `
const posts = JSON.parse(document.getElementById("posts").textContent);
const kept = { get: (sha) => localStorage.getItem("look-" + sha) || undefined, set: (sha, look) => localStorage.setItem("look-" + sha, look) };
window.viewer = CadenzaViewer.renderPost(document.getElementById("view"), posts, {
  resolveFile: (sha, name) => Promise.resolve("/files/" + name),
  pageLook: kept,
  openLink: (url) => (window.opened = url),
  ${kind === "web" ? 'pageFrame: "/page-frame.html",' : ""}
});`;

export class Host {
  theme: Theme = { scheme: "cadenza", mode: "light" };
  names: string[] = [];
  /** Pages that are no file in pages/. */
  extra: Record<string, string> = {};
  /** The app's font file, where a test needs one. */
  font: Buffer | undefined;
  private titles = new Map<Frame, string>();
  constructor(
    readonly page: Page,
    readonly kind: Kind,
  ) {}

  async open(names: string[], theme: Theme, width = 1440) {
    const { page, kind } = this;
    this.theme = theme;
    this.names = names;
    await page.setViewportSize({ width, height: 900 });
    if (kind === "public") await page.emulateMedia({ colorScheme: theme.mode });
    await page.route(`${ORIGIN}/**`, (route) => {
      const { pathname } = new URL(route.request().url());
      const js = (body: string) => route.fulfill({ contentType: "text/javascript", body });
      if (pathname === "/boot.js") return js(BOOT(kind));
      if (pathname.startsWith("/viewer/")) return js(read(join(dist, pathname.slice(8))));
      if (pathname === "/tokens.css")
        return route.fulfill({ contentType: "text/css", body: read(join(e2eDir, "../apps/web/src/theme/tokens.gen.css")) });
      if (pathname === "/page-frame.html")
        return route.fulfill({
          contentType: "text/html",
          headers: { "Content-Security-Policy": FRAME_POLICY },
          body: read(join(e2eDir, "../apps/web/public/page-frame.html")),
        });
      if (pathname.startsWith("/fonts/") && this.font) return route.fulfill({ contentType: "font/woff2", body: this.font });
      if (pathname.startsWith("/files/"))
        return route.fulfill({
          contentType: "text/html",
          body: this.extra[pathname.slice(7)] ?? pageHtml(pathname.slice(7).replace(/\.html$/, "")),
        });
      return route.fulfill({
        contentType: "text/html",
        headers: kind === "public" ? { "Content-Security-Policy": COPY_POLICY } : {},
        body: hostHtml(kind, this.theme, this.names),
      });
    });
    await page.goto(`${ORIGIN}/`);
    await this.shown();
  }

  /** Every page is drawn and its height is quiet. */
  async shown() {
    await expect(this.page.locator(".cz-page.cz-measuring")).toHaveCount(0);
    await expect(this.page.locator(".cz-page iframe")).toHaveCount(this.names.length);
    this.titles = new Map();
    for (const el of await this.page.locator(".cz-page iframe").elementHandles())
      this.titles.set((await el.contentFrame())!, (await el.getAttribute("title"))!);
  }

  /** The agent's document of the nth page. */
  agent(n = 0): Frame {
    const title = `${this.names[n]}.html`;
    return this.page.frames().find((f) => f.parentFrame() === this.page.mainFrame() && this.titles.get(f) === title)!;
  }

  async setTheme(t: Theme) {
    this.theme = t;
    if (this.kind === "public") return this.page.emulateMedia({ colorScheme: t.mode });
    await this.page.evaluate((to) => {
      document.documentElement.dataset.scheme = to.scheme;
      document.documentElement.dataset.mode = to.mode;
    }, t);
  }

  box(n = 0) {
    return this.page
      .locator(".cz-page iframe")
      .nth(n)
      .boundingBox()
      .then((b) => b!);
  }

  /** What the reader's screen uses around the page. */
  around() {
    return this.page.evaluate(() => {
      const probe = document.createElement("div");
      probe.className = "cz-md";
      document.querySelector(".cz-page")!.append(probe);
      const cs = getComputedStyle(probe);
      // What is painted behind the page, which on a copy's page is not the color of the viewer's own boxes.
      const bg = getComputedStyle(document.body).backgroundColor;
      const out = { color: "", bg, font: cs.fontFamily, size: cs.fontSize };
      probe.style.color = "var(--_text)";
      out.color = getComputedStyle(probe).color;
      probe.remove();
      return out;
    });
  }

  /** What the agent's page draws with. */
  inside(n = 0) {
    return this.agent(n).evaluate(() => {
      const html = getComputedStyle(document.documentElement);
      const body = getComputedStyle(document.body);
      return {
        bg: html.backgroundColor,
        bodyBg: body.backgroundColor,
        color: body.color,
        font: body.fontFamily,
        size: body.fontSize,
        scheme: html.colorScheme,
        // Nothing is cut off and nothing scrolls up and down inside.
        fits: document.documentElement.scrollHeight <= window.innerHeight + 1,
        need: document.documentElement.scrollHeight,
        wide: document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
      };
    });
  }

  async shot(name: string) {
    if (!SHOTS) return;
    mkdirSync(SHOTS, { recursive: true });
    const tall = await this.page.evaluate(() => document.documentElement.scrollHeight);
    await this.page.screenshot({ path: join(SHOTS, `${name}.png`), fullPage: tall <= 3200, animations: "disabled" });
  }
}

export const LIGHT: Theme = { scheme: "cadenza", mode: "light" };
export const DARK: Theme = { scheme: "cadenza", mode: "dark" };
export const OTHER_LIGHT: Theme = { scheme: "solarized", mode: "light" };
export const OTHER_DARK: Theme = { scheme: "nord", mode: "dark" };
export const screenPart = (height = 900) => Math.round(height * 0.7);

export const rgbOf = (text: string) =>
  (/rgba?\(([^)]+)\)/.exec(text)?.[1] ?? "0,0,0").split(/[ ,/]+/).map(Number) as [number, number, number];
/** 0 for black to 1 for white. */
export const light = (text: string) => (Math.max(...rgbOf(text).slice(0, 3)) + Math.min(...rgbOf(text).slice(0, 3))) / 510;
const lum = (text: string) => {
  const [r, g, b] = rgbOf(text).map((v) => (v / 255 <= 0.03928 ? v / 3294.6 : ((v / 255 + 0.055) / 1.055) ** 2.4)) as [
    number,
    number,
    number,
  ];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
export const contrast = (a: string, b: string) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05);

/** Computed values in the agent's page: "selector|property" each. */
export const styles = (frame: Frame, asked: string[]) =>
  frame.evaluate(
    (list) =>
      list.map((one) => {
        const [selector, name] = one.split("|") as [string, string];
        return getComputedStyle(document.querySelector(selector)!).getPropertyValue(name);
      }),
    asked,
  );

/**
 * Run in the agent's page: text a reader could not read (under 4.5 to 1 on what is behind it) and, on a dark screen,
 * blocks left light. Words straight in the body count, and a label in a drawing against the shape under it; text on
 * pictures is not judged.
 */
export function audit(dark: boolean) {
  const parse = (text: string) => {
    const m = /rgba?\(([^)]+)\)/.exec(text);
    if (!m) return null;
    const n = m[1]!.split(/[ ,/]+/).map(Number);
    return [n[0]!, n[1]!, n[2]!, n.length > 3 ? n[3]! : 1] as const;
  };
  const lumOf = (c: readonly number[]) => {
    const [r, g, b] = c.slice(0, 3).map((v) => (v / 255 <= 0.03928 ? v / 3294.6 : ((v / 255 + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
  };
  const own = (el: Element) => {
    const cs = getComputedStyle(el);
    if (cs.backgroundImage.includes("url(")) return "picture" as const;
    const c = parse(cs.backgroundImage.includes("gradient") ? cs.backgroundImage : cs.backgroundColor);
    return c && c[3] >= 0.5 ? c : null;
  };
  const behind = (el: Element) => {
    for (let at: Element | null = el; at; at = at.parentElement) {
      const c = own(at);
      if (c) return c;
    }
    return [255, 255, 255, 1] as const;
  };
  const name = (el: Element) =>
    `${el.tagName.toLowerCase()}${el.id ? `#${el.id}` : ""}${el.classList.length ? `.${[...el.classList].join(".")}` : ""}`;
  const unreadable: string[] = [];
  const blocks: string[] = [];
  const judge = (who: string, ink: readonly number[] | null, under: readonly number[] | "picture" | null) => {
    if (!under || under === "picture" || !ink || !ink[3]) return;
    const seen = [0, 1, 2].map((i) => under[i]! + (ink[i]! - under[i]!) * ink[3]!);
    const ratio = (Math.max(lumOf(seen), lumOf(under)) + 0.05) / (Math.min(lumOf(seen), lumOf(under)) + 0.05);
    if (ratio < 4.45) unreadable.push(`${who} ${ink.slice(0, 3).join(",")} on ${under.slice(0, 3).join(",")} = ${ratio.toFixed(2)}`);
  };
  // What a shape in a drawing is painted with; one that repeats another has that one's color.
  const paint = (hit: Element) => {
    const id = hit.tagName === "use" ? (hit.getAttribute("href") ?? "") : "";
    const shape = id ? document.querySelector(`${id} [fill]`) : null;
    return parse(getComputedStyle(shape ?? hit).fill);
  };
  for (const el of document.body.querySelectorAll<SVGElement>("svg text")) {
    const box = el.getBoundingClientRect();
    if (!box.width) continue;
    let under: readonly number[] | "picture" | null = null;
    for (const hit of document.elementsFromPoint(box.left + box.width / 2, box.top + box.height / 2)) {
      if (hit === el || hit.parentNode === el) continue;
      under = hit instanceof SVGElement && hit.ownerSVGElement ? paint(hit) : behind(hit);
      if (under && (under === "picture" || (under[3] ?? 1) >= 0.5)) break;
      under = null;
    }
    judge(name(el), parse(getComputedStyle(el).fill), under);
  }
  for (const el of [document.body, ...document.body.querySelectorAll<HTMLElement>("*")]) {
    if (el instanceof SVGElement || el.closest("svg")) continue;
    const box = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    if (!box.width || !box.height || cs.visibility !== "visible") continue;
    const back = own(el);
    if (dark && back && back !== "picture" && box.width >= 120 && box.height >= 40) {
      if ((Math.max(back[0], back[1], back[2]) + Math.min(back[0], back[1], back[2])) / 510 > 0.75)
        blocks.push(`${name(el)} ${cs.backgroundColor}`);
    }
    if (![...el.childNodes].some((n) => n.nodeType === 3 && n.nodeValue!.trim())) continue;
    judge(name(el), parse(cs.color), behind(el));
  }
  return { unreadable, blocks, took: performance.getEntriesByName("cz-look")[0]?.duration ?? -1 };
}
