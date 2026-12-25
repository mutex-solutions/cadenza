// An agent's web page drawn in the page, in a real browser and without a server: the built viewer on a page with the
// web app's themes ("web", with the app's own frame document) and on one with a copy page's policy ("public", where no
// script of the agent's page runs). The pages are files in pages/, like those agents post.
import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Frame, type Page, test } from "@playwright/test";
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
const SHOTS = process.env.CADENZA_SHOTS;

type Kind = "web" | "public";
interface Theme {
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

class Host {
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

const LIGHT: Theme = { scheme: "cadenza", mode: "light" };
const DARK: Theme = { scheme: "cadenza", mode: "dark" };
const OTHER_LIGHT: Theme = { scheme: "solarized", mode: "light" };
const OTHER_DARK: Theme = { scheme: "nord", mode: "dark" };
const screenPart = (height = 900) => Math.round(height * 0.7);

const rgbOf = (text: string) => (/rgba?\(([^)]+)\)/.exec(text)?.[1] ?? "0,0,0").split(/[ ,/]+/).map(Number) as [number, number, number];
/** 0 for black to 1 for white. */
const light = (text: string) => (Math.max(...rgbOf(text).slice(0, 3)) + Math.min(...rgbOf(text).slice(0, 3))) / 510;
const lum = (text: string) => {
  const [r, g, b] = rgbOf(text).map((v) => (v / 255 <= 0.03928 ? v / 3294.6 : ((v / 255 + 0.055) / 1.055) ** 2.4)) as [
    number,
    number,
    number,
  ];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const contrast = (a: string, b: string) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05);

/** Computed values in the agent's page: "selector|property" each. */
const styles = (frame: Frame, asked: string[]) =>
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
 * blocks left light. Text in drawings and on pictures is not judged.
 */
function audit(dark: boolean) {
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
  for (const el of document.body.querySelectorAll<HTMLElement>("*")) {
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
    const under = behind(el);
    const ink = parse(cs.color);
    if (under === "picture" || !ink || !ink[3]) continue;
    const seen = [0, 1, 2].map((i) => under[i]! + (ink[i]! - under[i]!) * ink[3]);
    const ratio = (Math.max(lumOf(seen), lumOf(under)) + 0.05) / (Math.min(lumOf(seen), lumOf(under)) + 0.05);
    if (ratio < 4.45) unreadable.push(`${name(el)} ${cs.color} on ${under.slice(0, 3).join(",")} = ${ratio.toFixed(2)}`);
  }
  return { unreadable, blocks, took: performance.getEntriesByName("cz-look")[0]?.duration ?? -1 };
}

// A page as agents write them: white and grays, a few colors that mean something, system fonts.
const STYLED = `<!doctype html><html><head><style>
@font-face{font-family:"Brand";src:url(data:font/woff2;base64,d09GMgABAAAAAA) format("woff2")}
:root{--edge:#e5e7eb;--soft:#6b7280}
body{margin:0;padding:24px;background:#f7f7f8;color:#222;font-family:system-ui,-apple-system,"Segoe UI",sans-serif}
.card{background:#fff;border:1px solid var(--edge);border-radius:8px;padding:16px;box-shadow:0 1px 3px rgba(0,0,0,.2);transition:background-color 9s,color 9s}
.muted{color:var(--soft)}
.head{background:linear-gradient(#ffffff,#eeeeee);padding:8px}
.brand{background:#2563eb;color:#fff;padding:4px 8px}
.warn{color:#92400e}.ok{color:#60a5fa}.tile{border:1px solid #e2e8f0}
.big{font-size:40px;width:300px}
code{font-family:Menlo,Consolas,monospace}
.logo{font-family:"Brand",serif}.serif{font-family:Georgia,"Times New Roman",serif}
</style></head><body>
<div class="card"><p id="text">Text</p><p class="muted">Muted</p><p id="inline" style="color:#666;background:#fafafa">Inline</p>
<div class="head">Head</div><span class="brand">Brand</span><p class="warn">Warn</p><p class="ok">Fine</p><p class="big">Big</p>
<code>code</code> <span class="logo">Logo</span><p class="serif">Serif</p>
<svg width="120" height="40"><rect id="bar" width="60" height="20" fill="#3b82f6"/><rect id="rail" y="24" width="120" height="6" fill="#e5e7eb"/><text id="label" x="0" y="38" fill="#333">label</text><rect id="hot" x="60" width="60" height="20" fill="#fbbf24"/><text id="onhot" x="64" y="14" fill="#222">hot</text></svg>
<p class="tile">Tile</p>
</div></body></html>`;
const STYLED_ASKED = [
  "body|background-color",
  ".card|background-color",
  ".card|border-top-color",
  ".card|box-shadow",
  "#text|color",
  ".muted|color",
  "#inline|color",
  "#inline|background-color",
  ".head|background-image",
  ".brand|background-color",
  ".brand|color",
  ".warn|color",
  ".ok|color",
  ".big|font-size",
  ".big|width",
  "code|font-family",
  ".logo|font-family",
  ".serif|font-family",
  "body|font-family",
  "#bar|fill",
  "#rail|fill",
  "#label|fill",
  "#onhot|fill",
  ".tile|border-top-color",
];
const styled = async (frame: Frame) => {
  const got = await styles(frame, STYLED_ASKED);
  return Object.fromEntries(STYLED_ASKED.map((key, at) => [key.replace("|", " "), got[at]!])) as Record<string, string>;
};

// Pages with a design meant as one: what makes each so, and its own background.
const DESIGNS: Record<string, [html: string, paper: string]> = {
  navy: ["<!doctype html><style>body{background:#0b1020;color:#e6e9f2}</style><h1>Night</h1><p>Words</p>", "rgb(11, 16, 32)"],
  brand: ["<!doctype html><style>body{background:#2563eb;color:#fff}</style><h1>Brand</h1><p>Words</p>", "rgb(37, 99, 235)"],
  screen: [
    "<!doctype html><style>body{margin:0}.app{height:100vh;background:#fff;color:#111}</style><div class=app><h1>App</h1><p>Words</p></div>",
    "rgba(0, 0, 0, 0)",
  ],
  photo: [
    `<!doctype html><style>body{background:#eee url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='8' height='8'%3E%3Crect width='4' height='4' fill='%23ccc'/%3E%3C/svg%3E");color:#111}</style><h1>Paper</h1><p>Words</p>`,
    "rgb(238, 238, 238)",
  ],
  both: [
    "<!doctype html><style>body{background:#fff;color:#111}@media (prefers-color-scheme:dark){body{background:#111;color:#eee}}</style><h1>Both</h1><p>Words</p>",
    "rgb(255, 255, 255)",
  ],
};

for (const kind of ["web", "public"] as const) {
  test.describe(kind, () => {
    test("a plain report is as tall as what it shows, in the reader's colors and font, with no bar", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["report"], DARK);
      const [around, inside, box] = [await host.around(), await host.inside(), await host.box()];
      expect(inside.fits).toBe(true);
      expect(Math.abs(box.height - inside.need)).toBeLessThanOrEqual(1);
      expect(inside.bg).toBe(around.bg);
      expect(inside.color).toBe(around.color);
      expect(inside.font).toBe(around.font);
      expect(inside.size).toBe(around.size);
      expect(inside.scheme).toBe("dark");
      // No box, no bar: the frame is as wide as the text around it and nothing is offered under it.
      const above = (await page.locator("#above").boundingBox())!;
      expect(box.x).toBeCloseTo(above.x, 0);
      expect(box.width).toBeCloseTo(above.width, 0);
      await expect(page.locator(".cz-page-line")).toBeHidden();
      expect(await page.locator(".cz-webpage").evaluate((el) => getComputedStyle(el).borderTopWidth)).toBe("0px");
      // The text below follows right after it.
      const below = (await page.locator("#below").boundingBox())!;
      expect(below.y - (box.y + box.height)).toBeLessThan(40);
    });

    test("a change of theme reaches the open page without loading it again", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["opens-later"], LIGHT);
      const before = await host.inside();
      // What the reader did in the page: a mark on the document, and for a page whose scripts run, an open tab.
      await host.agent().evaluate(() => {
        document.title = "kept";
        (document.getElementById("note") as HTMLInputElement).value = "my words";
      });
      await host.setTheme(DARK);
      await expect.poll(async () => (await host.inside()).bg).not.toBe(before.bg);
      const [around, inside] = [await host.around(), await host.inside()];
      expect(inside.bg).toBe(around.bg);
      expect(inside.color).toBe(around.color);
      expect(inside.scheme).toBe("dark");
      expect(await host.agent().evaluate(() => [document.title, (document.getElementById("note") as HTMLInputElement).value])).toEqual([
        "kept",
        "my words",
      ]);
    });

    test("content that opens later makes the page taller, and closing it makes it shorter", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["opens-later"], LIGHT);
      const closed = (await host.box()).height;
      await host.agent().locator("summary").click();
      await expect.poll(async () => (await host.box()).height).toBeGreaterThan(closed + 300);
      expect((await host.inside()).fits).toBe(true);
      await host.agent().locator("summary").click();
      await expect.poll(async () => Math.abs((await host.box()).height - closed)).toBeLessThanOrEqual(1);
    });

    test("a mock as tall as its window keeps the height of the screen part, scrolls inside and offers Full screen", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["mock-100vh"], LIGHT);
      expect(Math.round((await host.box()).height)).toBe(screenPart());
      await expect(page.getByRole("button", { name: "Full screen", exact: true })).toBeVisible();
      expect(
        await host.agent().evaluate(() => document.querySelector("main")!.scrollHeight > document.querySelector("main")!.clientHeight),
      ).toBe(true);
    });

    for (const name of ["follows-frame", "half-height"])
      test(`a page sized by its frame (${name}) neither grows nor shrinks for ever`, async ({ page }) => {
        const host = new Host(page, kind);
        const heights: number[] = [];
        await page.exposeFunction("sawHeight", (h: number) => heights.push(h));
        await page.addInitScript(() => {
          new MutationObserver(() => {
            const wrap = document.querySelector<HTMLElement>(".cz-page");
            if (wrap)
              (window as unknown as { sawHeight: (h: number) => void }).sawHeight(
                parseFloat(wrap.style.getPropertyValue("--cz-page-h")) || 0,
              );
          }).observe(document, { subtree: true, attributes: true, attributeFilter: ["style"] });
        });
        await host.open([name], LIGHT);
        expect(Math.round((await host.box()).height)).toBe(screenPart());
        // It was followed a few times, then left at the height of the screen part.
        expect(heights.filter((h) => h > 0).length).toBeLessThanOrEqual(3);
        await expect(page.getByRole("button", { name: "Full screen", exact: true })).toBeVisible();
        // Inside, the rest can be reached by scrolling.
        expect(await host.agent().evaluate(() => getComputedStyle(document.documentElement).overflowY)).not.toBe("hidden");
      });

    test("a wide table scrolls sideways inside the page, which offers Full screen", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["wide-table"], LIGHT, 390);
      const inside = await host.inside();
      expect(inside.wide).toBe(true);
      expect(inside.fits).toBe(true);
      const box = await host.box();
      expect(box.width).toBeLessThanOrEqual(390);
      // The app's page itself does not scroll sideways.
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      const full = page.getByRole("button", { name: "Full screen", exact: true });
      await full.click();
      await expect.poll(async () => (await host.box()).width).toBe(390);
      expect((await host.box()).height).toBeGreaterThan(800);
      await page.keyboard.press("Escape");
      await expect.poll(async () => Math.abs((await host.box()).height - box.height)).toBeLessThanOrEqual(1);
    });

    test("a page with white boxes is in the reader's theme from the start, and the choice of Original is kept", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["half-styled"], DARK);
      const original = page.getByRole("button", { name: "Original" });
      const mine = page.getByRole("button", { name: "My theme" });
      await expect(mine).toHaveAttribute("aria-pressed", "true");
      expect((await host.inside()).bg).toBe((await host.around()).bg);
      expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });
      expect((await host.inside()).fits).toBe(true);
      await original.click();
      await expect(original).toHaveAttribute("aria-pressed", "true");
      await expect
        .poll(() => styles(host.agent(), [".box|background-color", "body|color"]))
        .toEqual(["rgb(255, 255, 255)", "rgb(0, 0, 0)"]);
      expect(await page.locator(".cz-page iframe").evaluate((el) => getComputedStyle(el).backgroundColor)).toBe("rgb(255, 255, 255)");
      await page.reload();
      await host.shown();
      await expect(page.getByRole("button", { name: "Original" })).toHaveAttribute("aria-pressed", "true");
      expect(await styles(host.agent(), [".box|background-color"])).toEqual(["rgb(255, 255, 255)"]);
    });

    test("a background a page gives its body is the reader's in My theme, and fills its whole place in Original", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["dashboard"], DARK);
      await expect(page.getByRole("button", { name: "My theme" })).toHaveAttribute("aria-pressed", "true");
      expect((await host.inside()).bodyBg).toBe((await host.around()).bg);
      await page.getByRole("button", { name: "Original" }).click();
      // Nothing of ours is painted over the page: the browser spreads the body's color over the frame.
      await expect
        .poll(() =>
          host
            .agent()
            .evaluate(() => [getComputedStyle(document.documentElement).backgroundColor, getComputedStyle(document.body).backgroundColor]),
        )
        .toEqual(["rgba(0, 0, 0, 0)", "rgb(243, 245, 249)"]);
    });

    test("grays become the theme's in their order, colors with meaning stay, and Original brings every value back", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["styled.html"] = STYLED;
      await host.open(["styled"], DARK);
      const around = await host.around();
      const dark = await styled(host.agent());
      // The page's own background is the screen's; a card stays apart from it, at once though the page animates its
      // colors; lines and text keep their order.
      expect(dark["body background-color"]).toBe(around.bg);
      expect(dark[".card background-color"]).not.toBe(around.bg);
      expect(light(dark[".card background-color"]!)).toBeLessThan(0.4);
      expect(light(dark[".card border-top-color"]!)).toBeLessThan(0.5);
      expect(dark[".card border-top-color"]).not.toBe(dark[".card background-color"]);
      const [text, muted] = [
        contrast(dark["#text color"]!, dark[".card background-color"]!),
        contrast(dark[".muted color"]!, dark[".card background-color"]!),
      ];
      expect(muted).toBeGreaterThanOrEqual(4.5);
      expect(text).toBeGreaterThan(muted);
      // Inline styles, variables and gradients alike.
      expect(light(dark["#inline background-color"]!)).toBeLessThan(0.4);
      expect(contrast(dark["#inline color"]!, dark["#inline background-color"]!)).toBeGreaterThanOrEqual(4.5);
      expect(dark[".head background-image"]).not.toContain("255, 255, 255");
      // A dark shadow, a brand color and a drawing's colors stay; the drawing's grays follow.
      expect(dark[".card box-shadow"]).toContain("rgba(0, 0, 0, 0.2)");
      expect(dark[".brand background-color"]).toBe("rgb(37, 99, 235)");
      expect(light(dark[".brand color"]!)).toBeGreaterThan(0.8);
      expect(dark["#bar fill"]).toBe("rgb(59, 130, 246)");
      expect(light(dark["#rail fill"]!)).toBeLessThan(0.5);
      expect(light(dark["#label fill"]!)).toBeGreaterThan(0.6);
      // A label on a colored shape is judged against that shape, and a faintly tinted line is a line.
      expect(contrast(dark["#onhot fill"]!, "rgb(251, 191, 36)")).toBeGreaterThanOrEqual(4.5);
      expect(light(dark[".tile border-top-color"]!)).toBeLessThan(0.5);
      // A color that reads well stays as it is; one that would not is moved in lightness only.
      expect(dark[".ok color"]).toBe("rgb(96, 165, 250)");
      expect(dark[".warn color"]).not.toBe("rgb(146, 64, 14)");
      expect(contrast(dark[".warn color"]!, dark[".card background-color"]!)).toBeGreaterThanOrEqual(4.5);
      const [r, g, b] = rgbOf(dark[".warn color"]!);
      expect(r > g && g > b).toBe(true);
      // Fonts are the reader's, a font the page brought stays; sizes and layout stay.
      expect(dark["body font-family"]).toBe(around.font);
      expect(dark[".serif font-family"]).toBe(around.font);
      expect(dark["code font-family"]).not.toContain("Menlo");
      expect(dark["code font-family"]).toBe(
        await host.agent().evaluate(() => getComputedStyle(document.documentElement).getPropertyValue("--cz-mono").trim()),
      );
      expect(dark[".logo font-family"]).toContain("Brand");
      expect([dark[".big font-size"], dark[".big width"]]).toEqual(["40px", "300px"]);
      expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });

      // Another theme while the page is open: light, then another dark one.
      await host.setTheme(OTHER_LIGHT);
      await expect.poll(async () => light((await styled(host.agent()))[".card background-color"]!)).toBeGreaterThan(0.7);
      const sun = await styled(host.agent());
      expect(sun["body background-color"]).toBe((await host.around()).bg);
      expect(sun[".warn color"]).toBe("rgb(146, 64, 14)");
      expect(sun[".ok color"]).not.toBe("rgb(96, 165, 250)");
      expect(await host.agent().evaluate(audit, false)).toMatchObject({ unreadable: [] });
      await host.setTheme(OTHER_DARK);
      await expect.poll(async () => light((await styled(host.agent()))[".card background-color"]!)).toBeLessThan(0.4);
      // A copy's page has one dark look; the app has several.
      if (kind === "web") expect((await styled(host.agent()))[".card background-color"]).not.toBe(dark[".card background-color"]);

      await page.getByRole("button", { name: "Original" }).click();
      await expect.poll(async () => (await styled(host.agent()))["body background-color"]).toBe("rgb(247, 247, 248)");
      expect(await styled(host.agent())).toMatchObject({
        ".card background-color": "rgb(255, 255, 255)",
        ".card border-top-color": "rgb(229, 231, 235)",
        "#text color": "rgb(34, 34, 34)",
        ".muted color": "rgb(107, 114, 128)",
        "#inline color": "rgb(102, 102, 102)",
        "#inline background-color": "rgb(250, 250, 250)",
        ".head background-image": "linear-gradient(rgb(255, 255, 255), rgb(238, 238, 238))",
        ".brand color": "rgb(255, 255, 255)",
        ".warn color": "rgb(146, 64, 14)",
        ".ok color": "rgb(96, 165, 250)",
        "#rail fill": "rgb(229, 231, 235)",
        "#label fill": "rgb(51, 51, 51)",
        "#onhot fill": "rgb(34, 34, 34)",
      });
      const plain = await styled(host.agent());
      expect(plain["code font-family"]).toContain("Menlo");
      expect(plain["body font-family"]).toContain("system-ui");
      expect(await host.agent().evaluate(() => document.getElementById("inline")!.getAttribute("style"))).not.toContain("important");
      await page.getByRole("button", { name: "My theme" }).click();
      await expect.poll(async () => light((await styled(host.agent()))[".card background-color"]!)).toBeLessThan(0.4);
    });

    test("a page with a design meant as one starts as Original and is left alone, until the reader asks for My theme", async ({ page }) => {
      const host = new Host(page, kind);
      for (const [name, [html]] of Object.entries(DESIGNS)) host.extra[`${name}.html`] = html;
      const names = Object.keys(DESIGNS);
      await host.open(names, DARK);
      await expect(page.getByRole("button", { name: "Original" })).toHaveCount(names.length);
      for (const [n, name] of names.entries()) {
        // Rules of its own for light and dark follow the device. Where that is dark like the reader's screen (a copy's
        // page here) the page is left to them; in the app, on a light device with a dark theme, it is translated.
        if (name === "both" && kind === "web") {
          await expect(page.getByRole("button", { name: "My theme" }).nth(n)).toHaveAttribute("aria-pressed", "true");
          expect((await host.inside(n)).bodyBg).toBe((await host.around()).bg);
          continue;
        }
        await expect(page.getByRole("button", { name: "Original" }).nth(n), name).toHaveAttribute("aria-pressed", "true");
        expect((await host.inside(n)).bodyBg, name).toBe(name === "both" ? "rgb(17, 17, 17)" : DESIGNS[name]![1]);
      }
      await page.getByRole("button", { name: "My theme" }).first().click();
      await expect.poll(async () => (await host.inside(0)).bodyBg).toBe((await host.around()).bg);
      expect(await host.agent(0).evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });
    });

    test("a page with its own design keeps it, and one in cascade layers is translated and comes back whole", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["dark-design", "layers"], LIGHT);
      expect((await host.inside(0)).bg).toBe("rgb(11, 16, 32)");
      await expect(page.getByRole("button", { name: "Original" })).toHaveCount(2);
      await expect(page.getByRole("button", { name: "Original" }).first()).toHaveAttribute("aria-pressed", "true");
      await expect(page.getByRole("button", { name: "My theme" }).nth(1)).toHaveAttribute("aria-pressed", "true");
      expect((await host.inside(1)).bodyBg).toBe((await host.around()).bg);
      await page.getByRole("button", { name: "Original" }).nth(1).click();
      await expect.poll(async () => (await host.inside(1)).bodyBg).toBe("rgb(253, 246, 227)");
      expect((await host.inside(1)).color).toBe("rgb(7, 54, 66)");
    });

    test("a page of three thousand elements is translated in a few frames of time", async ({ page }) => {
      const host = new Host(page, kind);
      const rules = Array.from(
        { length: 40 },
        (_, i) => `.c${i}{background:#${(255 - i).toString(16).repeat(3)};color:#${(30 + i).toString(16).repeat(3)};border:1px solid #ddd}`,
      );
      const rows = Array.from(
        { length: 1000 },
        (_, i) => `<div class="c${i % 40}"${i % 4 ? "" : ' style="color:#555;background:#fafafa"'}><span>row ${i}</span><b>${i}</b></div>`,
      );
      host.extra["many.html"] =
        `<!doctype html><style>body{background:#fff;color:#222;font-family:system-ui}${rules.join("")}</style>${rows.join("")}`;
      await host.open(["many"], DARK);
      expect(await host.agent().evaluate(() => document.querySelectorAll("*").length)).toBeGreaterThan(3000);
      const { took, blocks, unreadable } = await host.agent().evaluate(audit, true);
      expect([blocks, unreadable]).toEqual([[], []]);
      // The best of a few times says what the work costs, whatever else the machine is doing.
      const times = [took];
      for (const theme of [LIGHT, DARK, LIGHT, DARK]) {
        const before = (await host.inside()).bodyBg;
        await host.setTheme(theme);
        await expect.poll(async () => (await host.inside()).bodyBg).not.toBe(before);
        times.push((await host.agent().evaluate(audit, false)).took);
      }
      expect(Math.min(...times)).toBeGreaterThan(0);
      // Two frames of time on a quiet machine (12 to 26 ms measured); the limit leaves room for a busy one.
      expect(Math.min(...times)).toBeLessThan(100);
    });

    test("a page that uses the variables is always in the reader's theme", async ({ page }) => {
      const host = new Host(page, kind);
      await host.open(["variables"], OTHER_DARK);
      await expect(page.locator(".cz-page-line")).toBeHidden();
      const card = await host.agent().evaluate(() => getComputedStyle(document.querySelector(".card")!).backgroundColor);
      const surface = await page.evaluate(() => {
        const probe = document.createElement("span");
        probe.style.color = "var(--_surface)";
        document.querySelector(".cz-page")!.append(probe);
        const color = getComputedStyle(probe).color;
        probe.remove();
        return color;
      });
      expect(card).toBe(surface);
    });

    test("a page taller than the limit stops there and scrolls inside for the rest", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["tall.html"] = '<!doctype html><div style="height:80000px">tall</div><p id="end">end</p>';
      await host.open(["tall"], LIGHT);
      expect(Math.round((await host.box()).height)).toBe(50_000);
      await host.agent().evaluate(() => document.getElementById("end")!.scrollIntoView());
      expect(await host.agent().evaluate(() => window.scrollY)).toBeGreaterThan(20_000);
    });

    test("a link in the page still opens through the app, and the page learns nothing of the app", async ({ page }) => {
      const host = new Host(page, kind);
      host.extra["spy.html"] = `<!doctype html><a href="https://example.org/x">out</a><script>
        window.heard = [];
        addEventListener("message", (e) => heard.push(e.data));
        try { parent.document.title; window.reached = true } catch { window.reached = false }
      </script>`;
      await host.open(["spy"], DARK);
      await host.agent().locator("a").click();
      await expect.poll(() => page.evaluate(() => (window as unknown as { opened?: string }).opened)).toBe("https://example.org/x");
      if (kind === "web") {
        // Its own script runs, and hears none of what the app tells ours.
        await host.setTheme(LIGHT);
        await expect.poll(async () => (await host.inside()).scheme).toBe("light");
        expect(
          await host
            .agent()
            .evaluate(() => [
              (window as unknown as { heard: unknown[] }).heard.length,
              (window as unknown as { reached: boolean }).reached,
            ]),
        ).toEqual([0, false]);
      } else expect(await host.agent().evaluate(() => "heard" in window)).toBe(false);
    });
  });
}

test("where a copy's page keeps scripts off, a script-drawn chart stays empty and the rest is in the page", async ({ page }) => {
  const host = new Host(page, "public");
  await host.open(["dashboard"], LIGHT);
  expect((await host.inside()).fits).toBe(true);
  expect(
    await host
      .agent()
      .evaluate(() => (document.getElementById("bars") as HTMLCanvasElement).getContext("2d")!.getImageData(40, 250, 1, 1).data[3]),
  ).toBe(0);
});

test("the reader's own font files go into the page as data, and only those already loaded", async ({ page }) => {
  const host = new Host(page, "web");
  const font = readFileSync(join(e2eDir, "../apps/web/node_modules/@fontsource-variable/geist/files/geist-latin-wght-normal.woff2"));
  host.font = font;
  await page.addInitScript(() => {
    addEventListener("DOMContentLoaded", () => {
      const style = document.createElement("style");
      // The second face is for letters this page never shows: its file is not loaded, and not handed on.
      style.textContent = `:root{--prose:"Geist Variable",system-ui,sans-serif}
@font-face{font-family:"Geist Variable";src:url(/fonts/a.woff2) format("woff2");font-weight:100 900;unicode-range:U+0-FF}
@font-face{font-family:"Geist Variable";src:url(/fonts/b.woff2) format("woff2");font-weight:100 900;unicode-range:U+400-4FF}`;
      document.head.append(style);
      // The reader's screen shows text in that font, so its file is loaded.
      document.getElementById("above")!.style.fontFamily = '"Geist Variable"';
    });
  });
  await host.open(["report"], LIGHT);
  await expect
    .poll(() =>
      host
        .agent()
        .evaluate(() => [...document.fonts].filter((f) => f.family.includes("Geist Variable")).map((f) => `${f.unicodeRange} ${f.status}`)),
    )
    .toEqual(["U+0-FF loaded"]);
  // The page drew its text with it, and asked the network for nothing.
  expect(await host.agent().evaluate(() => document.fonts.check('16px "Geist Variable"'))).toBe(true);
});

test("what a page's script adds later is translated too", async ({ page }) => {
  const host = new Host(page, "web");
  host.extra["later.html"] = `<!doctype html><style>body{background:#fff;color:#222}</style><button>Add</button><script>
    document.querySelector("button").onclick = () => {
      const style = document.createElement("style");
      style.textContent = ".late{background:#fff;color:#333;padding:8px}";
      document.head.append(style);
      document.body.insertAdjacentHTML("beforeend", '<p class="late" id="late">By a rule</p><p id="own" style="background:#f5f5f5;color:#111">By its own style</p>');
    };
  </script>`;
  await host.open(["later"], DARK);
  await host.agent().locator("button").click();
  await expect
    .poll(async () => (await styles(host.agent(), ["#late|background-color", "#own|background-color"])).map(light).every((l) => l < 0.4))
    .toBe(true);
  expect(await host.agent().evaluate(audit, true)).toMatchObject({ unreadable: [], blocks: [] });
});

for (const [name, wanted] of [
  ["white", "theme"],
  ["navy", "original"],
] as const)
  test(`a ${name} page is never seen in another look first`, async ({ page }) => {
    const host = new Host(page, "web");
    // The page notes what it looks like at every frame; the app's page notes when it showed it.
    const notes = `<script>window.seen = []; (function tick() {
      if (document.body) seen.push([Date.now(), getComputedStyle(document.body).backgroundColor, getComputedStyle(document.documentElement).getPropertyValue("--cz-theme").trim()]);
      requestAnimationFrame(tick);
    })();</script>`;
    host.extra[`${name}.html`] =
      name === "white" ? `<!doctype html><style>body{background:#fff;color:#222}</style><h1>White</h1>${notes}` : DESIGNS.navy![0] + notes;
    await page.addInitScript(() => {
      new MutationObserver(() => {
        const wrap = document.querySelector(".cz-page");
        const w = window as unknown as { shownAt?: number };
        if (wrap && !wrap.classList.contains("cz-measuring") && wrap.querySelector("iframe") && !w.shownAt) w.shownAt = Date.now();
      }).observe(document, { subtree: true, childList: true, attributes: true, attributeFilter: ["class"] });
    });
    await host.open([name], DARK);
    const shownAt = await page.evaluate(() => (window as unknown as { shownAt: number }).shownAt);
    await expect
      .poll(() => host.agent().evaluate((t) => (window as unknown as { seen: [number][] }).seen.some((s) => s[0] > t), shownAt))
      .toBe(true);
    const seen = await host.agent().evaluate(() => (window as unknown as { seen: [number, string, string][] }).seen);
    const after = seen.filter(([at]) => at >= shownAt);
    expect(shownAt).toBeGreaterThan(0);
    if (wanted === "theme") expect(after.filter(([, bg]) => bg === "rgb(255, 255, 255)")).toEqual([]);
    else expect(after.filter(([, bg, mark]) => mark !== "" || bg !== "rgb(11, 16, 32)")).toEqual([]);
  });

// The eleven sample pages, and ten as agents write them.
const SAMPLES = [
  "report",
  "variables",
  "dashboard",
  "long-document",
  "dark-design",
  "mock-100vh",
  "wide-table",
  "half-styled",
  "opens-later",
  "follows-frame",
  "layers",
  "cards-report",
  "plan-badges",
  "compare-table",
  "timeline",
  "kpi-tiles",
  "flame-chart",
  "slides",
  "pricing",
  "diff-view",
  "form-mock",
];
/** Those with a design meant as one: they start as Original. */
const OWN_DESIGN = ["dark-design", "mock-100vh"];
const THEMES = [LIGHT, DARK, OTHER_LIGHT, OTHER_DARK];
const label = (t: Theme) => `${t.scheme} ${t.mode}`;

/** "theme", "original", or "none" where no switch is offered. */
async function startsAs(page: Page) {
  const original = page.getByRole("button", { name: "Original" });
  if (!(await original.isVisible())) return "none";
  return (await original.getAttribute("aria-pressed")) === "true" ? "original" : "theme";
}

for (const kind of ["web", "public"] as const)
  for (const theme of kind === "web" ? THEMES : [LIGHT, DARK])
    test(`every sample page can be read in ${label(theme)}, with nothing left as a light block (${kind})`, async ({ page }) => {
      test.setTimeout(240_000);
      const wrong: string[] = [];
      const own: string[] = [];
      for (const name of SAMPLES) {
        const host = new Host(page, kind);
        await page.unrouteAll();
        await host.open([name], theme);
        if ((await startsAs(page)) === "original") {
          own.push(name);
          continue;
        }
        const { unreadable, blocks } = await host.agent().evaluate(audit, theme.mode === "dark");
        wrong.push(...[...unreadable, ...blocks].map((line) => `${name}: ${line}`));
      }
      expect(wrong).toEqual([]);
      expect(own).toEqual(OWN_DESIGN);
    });

// Pictures for the eye: each sample page in My theme and Original side by side, and one sheet of its My theme pictures.
if (SHOTS)
  for (const kind of ["web", "public"] as const)
    for (const width of [390, 1440])
      for (const name of SAMPLES)
        test(`pictures: ${kind} ${name} ${width}`, async ({ page }) => {
          test.setTimeout(240_000);
          const sheet = await page.context().newPage();
          const figure = (title: string, png: Buffer) =>
            `<figure style="margin:0"><figcaption style="font:13px/2 sans-serif">${title}</figcaption><img style="display:block" src="data:image/png;base64,${png.toString("base64")}"></figure>`;
          const compose = async (path: string, figures: string[], columns: number) => {
            await sheet.setContent(
              `<body style="margin:8px;background:#777;color:#fff"><div style="display:grid;grid-template-columns:repeat(${columns},max-content);gap:8px;align-items:start">${figures.join("")}</div>`,
            );
            const size = await sheet.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.scrollHeight] as const);
            await sheet.setViewportSize({ width: size[0], height: Math.min(size[1], 6000) });
            await sheet.screenshot({ path, fullPage: true });
          };
          for (const part of ["pairs", "sheets"]) mkdirSync(join(SHOTS, part), { recursive: true });
          const mine: string[] = [];
          for (const theme of kind === "web" ? THEMES : [LIGHT, DARK]) {
            const host = new Host(page, kind);
            await page.unrouteAll();
            await host.open([name], theme, width);
            const starts = await startsAs(page);
            const snap = async (tall: number) => {
              const box = (await page.locator("main").boundingBox())!;
              return page.screenshot({
                fullPage: true,
                clip: { x: 0, y: 0, width, height: Math.min(box.y + box.height, tall) },
                animations: "disabled",
              });
            };
            const choose = async (button: string) => {
              await page.getByRole("button", { name: button }).click();
              // Pictures only: the page answers within its next measure.
              await page.waitForTimeout(500);
              await host.shown();
            };
            const shots: Record<string, Buffer> = {};
            if (starts === "original") {
              shots.original = await snap(2400);
              await choose("My theme");
              shots.theme = await snap(2400);
            } else {
              shots.theme = await snap(2400);
              if (starts === "theme") await choose("Original");
              shots.original = await snap(2400);
            }
            await page.evaluate(() => localStorage.clear());
            const note = starts === "none" ? "no switch" : `starts as ${starts === "theme" ? "My theme" : "Original"}`;
            await compose(
              join(SHOTS, "pairs", `${kind}-${name}-${width}-${theme.scheme}-${theme.mode}.png`),
              [figure(`My theme: ${name}, ${label(theme)}, ${width} px (${note})`, shots.theme), figure("Original", shots.original)],
              2,
            );
            mine.push(figure(`${label(theme)} (${note})`, shots.theme));
          }
          await compose(join(SHOTS, "sheets", `${kind}-${name}-${width}.png`), mine, width === 390 ? 4 : 2);
        });
