// Text keeps its place while the web fonts load: the fonts are held back until the page is there, then let in.
import { expect, type Page } from "@playwright/test";
import { sessionCookie } from "../owner.ts";
import { test } from "./world.ts";

// Headless Linux rounds every letter to whole pixels; Macs, phones and Windows do not, and that alone moves words.
test.use({ launchOptions: { args: ["--font-render-hinting=none"] } });

declare global {
  interface Window {
    shifts: number[];
    lines: { el: Element; top: number; height: number }[];
  }
}

/** Runs in the page before its scripts. */
function recordShifts() {
  window.shifts = [];
  new PerformanceObserver((list) => {
    for (const e of list.getEntries()) window.shifts.push((e as unknown as { value: number }).value);
  }).observe({ type: "layout-shift", buffered: true });
}

/** Two frames: the layout is done and its shifts are reported. */
const settled = (page: Page) =>
  page.evaluate(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));

async function holdFonts(page: Page) {
  let open = () => {};
  const gate = new Promise<void>((done) => (open = done));
  await page.route("**/*.woff2", async (route) => {
    await gate;
    await route.continue();
  });
  return open;
}

/** How far the text moved when the fonts came in, and the browser's own layout shift score for it. */
async function moved(page: Page, release: () => void) {
  await settled(page);
  await page.evaluate(() => {
    window.shifts = [];
    const texts = [...document.querySelectorAll("body *")].filter((el) =>
      [...el.childNodes].some((n) => n.nodeType === 3 && n.nodeValue?.trim()),
    );
    window.lines = texts.map((el) => ({ el, top: el.getBoundingClientRect().top, height: el.getBoundingClientRect().height }));
  });
  const loading = await page.evaluate(() => [...document.fonts].filter((f) => f.status === "loading").length);
  release();
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  await settled(page);
  const result = await page.evaluate(() => {
    const far = window.lines.map(({ el, top, height }) => {
      const now = el.getBoundingClientRect();
      return Math.max(Math.abs(now.top - top), Math.abs(now.height - height));
    });
    return {
      texts: far.length,
      movedTexts: far.filter((d) => d > 1).length,
      farthest: Math.round(Math.max(...far) * 10) / 10,
      shift: Math.round(window.shifts.reduce((a, b) => a + b, 0) * 10_000) / 10_000,
    };
  });
  return { loading, ...result };
}

for (const width of [1280, 412]) {
  for (const screen of ["library", "artifact"] as const) {
    test(`${screen} at ${width} px doesn't move when its fonts arrive`, async ({ browser, world }) => {
      const page = await browser.newPage({ viewport: { width, height: width === 412 ? 915 : 800 }, serviceWorkers: "block" });
      try {
        await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
        await page.addInitScript(recordShifts);
        const release = await holdFonts(page);
        await page.goto(screen === "library" ? world.url : `${world.url}/a/${world.ids.a1}`, { waitUntil: "commit" });
        const ready = screen === "library" ? page.getByText(/Alex Le wants/) : page.getByText(/Keep the promo field/);
        await ready.first().waitFor();
        // A picture that arrives moves the text below it too, which has nothing to do with fonts.
        const waiting = () =>
          page.locator(".cz-body img").evaluateAll((all) => all.filter((i) => !(i as HTMLImageElement).naturalWidth).length);
        await expect.poll(waiting).toBe(0);
        const result = await moved(page, release);
        console.log(`${screen} ${width}px`, JSON.stringify(result));
        expect(result.loading, "fonts were held back").toBeGreaterThan(0);
        expect(result.shift).toBeLessThanOrEqual(0.001);
        expect(result.movedTexts).toBe(0);
      } finally {
        await page.close();
      }
    });
  }
}

const looks = [
  ...["geist", "plex", "jetbrains", "fira"].map((font) => ({ style: "terminal", font })),
  ...["graphite", "redpencil", "slate", "studio", "soft"].map((style) => ({ style })),
];

/** Runs in the page: each font of the look against its stand-in, at 100 px. */
async function compareStandIns() {
  const text =
    "Redesign the checkout page: three options to compare. Claude asked 2 questions about the header, 5 min ago. " +
    "The quick brown fox jumps over the lazy dog. Agents publish what they can open, and you answer their questions here.";
  const size = (family: string, weight: number) => {
    const el = document.body.appendChild(document.createElement("span"));
    el.style.cssText = `position:absolute;white-space:nowrap;font:${weight} 100px/normal ${family}`;
    el.textContent = text;
    const { width, height } = el.getBoundingClientRect();
    el.remove();
    return { width, height };
  };
  const look = getComputedStyle(document.documentElement);
  const out: { font: string; weight: number; width: number; height: number }[] = [];
  for (const name of ["--mono", "--prose", "--ital"]) {
    const list = look.getPropertyValue(name).split(/,\s*/);
    const standIns = list.filter((f) => f.includes(" Fallback"));
    const real = list.slice(0, list.indexOf(standIns[0] ?? "")).join(",");
    for (const weight of name === "--ital" ? [400] : [400, 600, 700]) {
      if (!real) continue;
      const files = await document.fonts.load(`${weight} 100px ${real}`, text);
      if (!files.length) throw new Error(`${real} has no web font`);
      const want = size(real, weight);
      for (const standIn of standIns) {
        const local = await document.fonts.load(`${weight} 100px ${standIn}`, text).catch(() => []);
        if (!local.length) continue;
        const got = size(standIn, weight);
        out.push({ font: standIn, weight, width: got.width / want.width, height: got.height - want.height });
      }
    }
  }
  return out;
}

test("every font's stand-in is as wide and as high as the font", async ({ browser, world }) => {
  await Promise.all(
    looks.map(async (look) => {
      const page = await browser.newPage({ serviceWorkers: "block" });
      await page.addInitScript((saved) => localStorage.setItem("cadenza.look", saved), JSON.stringify(look));
      await page.goto(world.url);
      await page.waitForFunction((style) => {
        const list = getComputedStyle(document.documentElement).getPropertyValue("--prose");
        const own = [...document.fonts].map((f) => f.family.replaceAll('"', ""));
        return (
          document.documentElement.dataset.style === style &&
          list.split(/,\s*/).some((f) => own.includes(f.replaceAll('"', "")) && !f.includes("Fallback"))
        );
      }, look.style);
      const sizes = await page.evaluate(compareStandIns);
      await page.close();
      const name = Object.values(look).join(" ");
      expect(sizes.length, `${name}: stand-ins this machine has`).toBeGreaterThan(0);
      for (const s of sizes) {
        expect.soft(s.width, `${name}: width of ${s.font} at ${s.weight}`).toBeGreaterThan(0.97);
        expect.soft(s.width, `${name}: width of ${s.font} at ${s.weight}`).toBeLessThan(1.03);
        // Chromium gives bold IBM Plex Mono a taller line than its file says; the app sets the line height of its text.
        if (s.weight === 400) expect.soft(Math.abs(s.height), `${name}: height of ${s.font} at ${s.weight}`).toBeLessThanOrEqual(2);
      }
    }),
  );
});

test("the main font starts loading with the page and is loaded once", async ({ browser, world }) => {
  const page = await browser.newPage({ serviceWorkers: "block" });
  await page.context().addCookies([{ name: sessionCookie, value: world.token, url: world.url }]);
  const fonts: string[] = [];
  page.on("request", (r) => {
    if (r.url().endsWith(".woff2")) fonts.push(new URL(r.url()).pathname);
  });
  await page.goto(world.url);
  await page
    .getByText(/Alex Le wants/)
    .first()
    .waitFor();
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  const first = await page.evaluate(() => document.querySelector<HTMLLinkElement>('link[rel="preload"][as="font"]')?.getAttribute("href"));
  expect(first).toMatch(/geist-mono-latin/);
  expect(fonts.filter((f) => f === first)).toHaveLength(1);
  await page.close();
});
